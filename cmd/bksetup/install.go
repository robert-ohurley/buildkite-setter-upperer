package main

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"os"
	"runtime"
	"strings"
	"time"

	"buildkite-setter-upperer/internal/agent"
	"buildkite-setter-upperer/internal/config"
	"buildkite-setter-upperer/internal/logs"
	"buildkite-setter-upperer/internal/shell"
	"buildkite-setter-upperer/internal/steps"
	"buildkite-setter-upperer/internal/sysuser"
)

const agentUser = "buildkite-agent"

// paths is where an install puts things. Each host_<goos>.go defines hostPaths.
type paths struct {
	Bin     string // buildkite-agent binary
	CfgDir  string
	Cfg     string
	Hooks   string
	Home    string // agent user's home; builds and plugins live under it
	Builds  string
	Plugins string
	Log     string // agent log file; empty where the journal is used
}

// restartWrap marks a step as one whose pending work means the agent must restart.
type restartWrap func(steps.Func) steps.Func

// Each host_<goos>.go provides:
//
//	hostPaths() paths
//	preflight(ctx) error
//	setupSteps(p) []steps.Step                                  deps, user, directories
//	stopForUpgrade(ctx) error                                   before replacing a binary that may be running
//	serviceSteps(p, needsRestart, restartPending) []steps.Step  install and (re)start the service
//	agentLogs(ctx, p) (string, error)                           log output of the current agent run
//	serviceState(ctx) (enabled, running bool)
//	uninstall(ctx, purge) error

func install(ctx context.Context, o installOpts) error {
	p := hostPaths()
	if err := preflight(ctx); err != nil {
		return err
	}

	tags, err := config.Tags(o.queue, o.tags)
	if err != nil {
		return err
	}
	token, err := resolveToken(os.Getenv("BUILDKITE_AGENT_TOKEN"), o.dryRun, tokenInput)
	if err != nil {
		return err
	}
	cfg, err := config.Render(config.Agent{
		Token: token, Name: o.name, Tags: tags, Spawn: o.spawn,
		BuildPath: p.Builds, HooksPath: p.Hooks, PluginsPath: p.Plugins,
	})
	if err != nil {
		return err
	}

	rel := agent.DefaultClient()
	version := o.version
	if version == "latest" {
		if version, err = rel.LatestVersion(ctx); err != nil {
			return fmt.Errorf("resolve latest agent version: %w", err)
		}
	}
	if err := checkDowngrade(installedVersion(ctx, p.Bin), version, o.allowDowngrade); err != nil {
		return err
	}

	// Set when any step that affects the running agent has work to do.
	restart := false
	needsRestart := func(s steps.Func) steps.Func {
		check := s.CheckFn
		s.CheckFn = func(ctx context.Context) (bool, error) {
			done, err := check(ctx)
			if !done {
				restart = true
			}
			return done, err
		}
		return s
	}

	all := setupSteps(p)
	all = append(all,
		needsRestart(steps.Func{
			Desc: "install buildkite-agent " + version,
			CheckFn: func(ctx context.Context) (bool, error) {
				return installedVersion(ctx, p.Bin) == version, nil
			},
			ApplyFn: func(ctx context.Context) error {
				bin, err := rel.FetchBinary(ctx, version, runtime.GOOS, runtime.GOARCH)
				if err != nil {
					return err
				}
				if err := stopForUpgrade(ctx); err != nil {
					return err
				}
				return writeFile(p.Bin, bin, 0o755, "")
			},
		}),
		needsRestart(steps.Func{
			Desc:    "write " + p.Cfg,
			CheckFn: func(context.Context) (bool, error) { return sameContent(p.Cfg, cfg), nil },
			ApplyFn: func(context.Context) error { return writeFile(p.Cfg, cfg, 0o600, cfgOwner) },
		}),
	)
	all = append(all, serviceSteps(p, needsRestart, func() bool { return restart })...)

	if err := (steps.Runner{Out: os.Stdout, DryRun: o.dryRun}).Run(ctx, all); err != nil {
		return err
	}
	if o.dryRun {
		return nil
	}
	return waitForRegistration(ctx, p, 30*time.Second)
}

func status(ctx context.Context) error {
	p := hostPaths()
	version := installedVersion(ctx, p.Bin)
	if version == "" {
		version = "not installed"
	}
	text, _ := agentLogs(ctx, p)
	enabled, running := serviceState(ctx)
	fmt.Printf("binary:     %s (%s)\n", p.Bin, version)
	fmt.Printf("config:     %s (exists: %t)\n", p.Cfg, allExist(p.Cfg))
	fmt.Printf("enabled:    %t\n", enabled)
	fmt.Printf("running:    %t\n", running)
	fmt.Printf("registered: %t\n", logs.Registered(text))
	return nil
}

// checkReachable confirms egress to Buildkite. Any HTTP response counts; Proxy honours HTTPS_PROXY.
func checkReachable(ctx context.Context) error {
	client := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{Proxy: http.ProxyFromEnvironment}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://agent.buildkite.com/", nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("can't reach agent.buildkite.com: %w", err)
	}
	resp.Body.Close()
	return nil
}

// checkDowngrade refuses to replace installed with an older target unless allowed.
// An unparseable installed version is replaced, as before.
func checkDowngrade(installed, target string, allow bool) error {
	if installed == "" || allow {
		return nil
	}
	cmp, err := agent.CompareVersions(target, installed)
	if err != nil || cmp >= 0 {
		return nil
	}
	return fmt.Errorf("buildkite-agent %s is installed and %s is older; pass --allow-downgrade to replace it", installed, target)
}

func installedVersion(ctx context.Context, bin string) string {
	out, err := shell.Run(ctx, bin, "--version")
	if err != nil {
		return ""
	}
	v, _ := agent.ParseVersion(out)
	return v
}

// logFileSinceStart reads an agent log file and keeps only the current run.
func logFileSinceStart(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return logs.SinceStart(string(b)), nil
}

func waitForRegistration(ctx context.Context, p paths, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	var text string
	for time.Now().Before(deadline) {
		text, _ = agentLogs(ctx, p)
		if logs.Registered(text) {
			fmt.Println("agent registered")
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
	return fmt.Errorf("agent did not register within %s; last log lines:\n%s", timeout, tail(text, 20))
}

func allExist(paths ...string) bool {
	for _, p := range paths {
		if _, err := os.Stat(p); err != nil {
			return false
		}
	}
	return true
}

func sameContent(path string, want []byte) bool {
	got, err := os.ReadFile(path)
	return err == nil && bytes.Equal(got, want)
}

// writeFile writes atomically via a temp file and rename, optionally chowning to owner.
func writeFile(path string, data []byte, mode os.FileMode, owner string) error {
	tmp := path + ".bksetup-tmp"
	if err := os.WriteFile(tmp, data, mode); err != nil {
		return err
	}
	if err := os.Chmod(tmp, mode); err != nil {
		return err
	}
	if owner != "" {
		if err := sysuser.Chown(tmp, owner); err != nil {
			os.Remove(tmp)
			return err
		}
	}
	return os.Rename(tmp, path)
}

func removeAll(paths ...string) error {
	for _, p := range paths {
		fmt.Println("remove:", p)
		if err := os.RemoveAll(p); err != nil {
			return err
		}
	}
	return nil
}

func tail(s string, n int) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}
