package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"buildkite-setter-upperer/internal/agent"
	"buildkite-setter-upperer/internal/config"
	"buildkite-setter-upperer/internal/platform"
	"buildkite-setter-upperer/internal/service"
	"buildkite-setter-upperer/internal/shell"
	"buildkite-setter-upperer/internal/steps"
	"buildkite-setter-upperer/internal/sysuser"
)

const (
	agentUser  = "buildkite-agent"
	homeDir    = "/var/lib/buildkite-agent"
	buildsDir  = homeDir + "/builds"
	pluginsDir = homeDir + "/plugins"
	cfgDir     = "/etc/buildkite-agent"
	hooksDir   = cfgDir + "/hooks"
	cfgPath    = cfgDir + "/buildkite-agent.cfg"
	binPath    = "/usr/local/bin/buildkite-agent"
)

func install(ctx context.Context, o installOpts) error {
	if runtime.GOOS != "linux" {
		return fmt.Errorf("%s is not supported yet", runtime.GOOS)
	}
	if err := preflight(ctx); err != nil {
		return err
	}

	tags, err := config.Tags(o.queue, o.tags)
	if err != nil {
		return err
	}
	env := os.Getenv("BUILDKITE_AGENT_TOKEN")
	existing, _ := os.ReadFile(cfgPath)
	var in io.Reader = strings.NewReader("")
	if env == "" && config.TokenFromConfig(existing) == "" {
		if in, err = tokenInput(); err != nil {
			return err
		}
	}
	token, err := resolveToken(env, existing, in)
	if err != nil {
		return err
	}
	cfg, err := config.Render(config.Agent{
		Token: token, Name: o.name, Tags: tags, Spawn: o.spawn,
		BuildPath: buildsDir, HooksPath: hooksDir, PluginsPath: pluginsDir,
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

	all := []steps.Step{
		steps.Func{
			Desc:    "install git",
			CheckFn: func(context.Context) (bool, error) { _, err := exec.LookPath("git"); return err == nil, nil },
			ApplyFn: func(ctx context.Context) error {
				cmd, err := platform.InstallCommand(exec.LookPath, "git")
				if err != nil {
					return err
				}
				_, err = shell.Run(ctx, cmd[0], cmd[1:]...)
				return err
			},
		},
		steps.Func{
			Desc:    "create user " + agentUser,
			CheckFn: func(context.Context) (bool, error) { return sysuser.Exists(agentUser), nil },
			ApplyFn: func(ctx context.Context) error { return sysuser.CreateLinux(ctx, agentUser, homeDir) },
		},
		steps.Func{
			Desc:    "create directories",
			CheckFn: func(context.Context) (bool, error) { return allExist(cfgDir, hooksDir, buildsDir, pluginsDir), nil },
			ApplyFn: func(context.Context) error {
				// /etc stays root owned so jobs can't rewrite hooks or config.
				for _, d := range []string{cfgDir, hooksDir} {
					if err := os.MkdirAll(d, 0o755); err != nil {
						return err
					}
				}
				for _, d := range []string{homeDir, buildsDir, pluginsDir} {
					if err := os.MkdirAll(d, 0o755); err != nil {
						return err
					}
					if err := sysuser.Chown(d, agentUser); err != nil {
						return err
					}
				}
				return nil
			},
		},
		needsRestart(steps.Func{
			Desc: "install buildkite-agent " + version,
			CheckFn: func(ctx context.Context) (bool, error) {
				out, err := shell.Run(ctx, binPath, "--version")
				if err != nil {
					return false, nil
				}
				v, err := agent.ParseVersion(out)
				return err == nil && v == version, nil
			},
			ApplyFn: func(ctx context.Context) error {
				bin, err := rel.FetchBinary(ctx, version, runtime.GOOS, runtime.GOARCH)
				if err != nil {
					return err
				}
				return writeFile(binPath, bin, 0o755, "")
			},
		}),
		needsRestart(steps.Func{
			Desc:    "write " + cfgPath,
			CheckFn: func(context.Context) (bool, error) { return sameContent(cfgPath, cfg), nil },
			ApplyFn: func(context.Context) error { return writeFile(cfgPath, cfg, 0o600, agentUser) },
		}),
		needsRestart(steps.Func{
			Desc: "write " + service.UnitPath,
			CheckFn: func(context.Context) (bool, error) {
				return sameContent(service.UnitPath, service.Unit(binPath, cfgPath)), nil
			},
			ApplyFn: func(context.Context) error {
				return writeFile(service.UnitPath, service.Unit(binPath, cfgPath), 0o644, "")
			},
		}),
		steps.Func{
			Desc: "enable and start " + service.Name,
			CheckFn: func(ctx context.Context) (bool, error) {
				return !restart && service.IsEnabled(ctx) && service.IsActive(ctx), nil
			},
			ApplyFn: func(ctx context.Context) error {
				for _, f := range []func(context.Context) error{service.DaemonReload, service.Enable, service.Restart} {
					if err := f(ctx); err != nil {
						return err
					}
				}
				return nil
			},
		},
	}

	if err := (steps.Runner{Out: os.Stdout, DryRun: o.dryRun}).Run(ctx, all); err != nil {
		return err
	}
	if o.dryRun {
		return nil
	}
	return waitForRegistration(ctx, 30*time.Second)
}

func preflight(ctx context.Context) error {
	if os.Geteuid() != 0 {
		return errors.New("must run as root (try: sudo -E bksetup install ...)")
	}
	if _, err := exec.LookPath("systemctl"); err != nil {
		return errors.New("systemctl not found; only systemd hosts are supported")
	}
	if _, err := os.Stat("/run/systemd/system"); err != nil {
		return errors.New("systemd is not running as init")
	}
	if out, err := shell.Run(ctx, "dpkg-query", "-W", "-f=${Status}", agentUser); err == nil && strings.Contains(out, "installed") {
		return errors.New("the buildkite-agent apt package is installed; remove it first (apt remove buildkite-agent)")
	}
	if _, err := shell.Run(ctx, "rpm", "-q", agentUser); err == nil {
		return errors.New("the buildkite-agent rpm is installed; remove it first")
	}

	// Any HTTP response means we got through; Proxy honours HTTPS_PROXY.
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

func waitForRegistration(ctx context.Context, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	var logs string
	for time.Now().Before(deadline) {
		logs, _ = service.Logs(ctx)
		if service.Registered(logs) {
			fmt.Println("agent registered")
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
	return fmt.Errorf("agent did not register within %s; last log lines:\n%s", timeout, tail(logs, 20))
}

func uninstall(ctx context.Context, purge bool) error {
	if runtime.GOOS != "linux" {
		return fmt.Errorf("%s is not supported yet", runtime.GOOS)
	}
	if os.Geteuid() != 0 {
		return errors.New("must run as root")
	}
	if _, err := os.Stat(service.UnitPath); err == nil {
		if err := service.Stop(ctx); err != nil {
			return err
		}
		if err := service.Disable(ctx); err != nil {
			return err
		}
	}
	for _, p := range []string{service.UnitPath, binPath, cfgDir} {
		fmt.Println("remove:", p)
		if err := os.RemoveAll(p); err != nil {
			return err
		}
	}
	if err := service.DaemonReload(ctx); err != nil {
		return err
	}
	if !purge {
		return nil
	}
	fmt.Println("remove:", homeDir)
	if err := os.RemoveAll(homeDir); err != nil {
		return err
	}
	if sysuser.Exists(agentUser) {
		fmt.Println("remove user:", agentUser)
		return sysuser.DeleteLinux(ctx, agentUser)
	}
	return nil
}

func status(ctx context.Context) error {
	version := "not installed"
	if out, err := shell.Run(ctx, binPath, "--version"); err == nil {
		version, _ = agent.ParseVersion(out)
	}
	logs, _ := service.Logs(ctx)
	fmt.Printf("binary:     %s (%s)\n", binPath, version)
	fmt.Printf("config:     %s (exists: %t)\n", cfgPath, allExist(cfgPath))
	fmt.Printf("enabled:    %t\n", service.IsEnabled(ctx))
	fmt.Printf("active:     %t\n", service.IsActive(ctx))
	fmt.Printf("registered: %t\n", service.Registered(logs))
	return nil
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

func tail(s string, n int) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}
