package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	"buildkite-setter-upperer/internal/service"
	"buildkite-setter-upperer/internal/shell"
	"buildkite-setter-upperer/internal/steps"
	"buildkite-setter-upperer/internal/sysuser"
)

// cfgOwner owns the cfg so the agent can read its 0600 token file.
const cfgOwner = agentUser

func hostPaths() paths {
	return paths{
		Bin:     "/usr/local/bin/buildkite-agent",
		CfgDir:  "/etc/buildkite-agent",
		Cfg:     "/etc/buildkite-agent/buildkite-agent.cfg",
		Hooks:   "/etc/buildkite-agent/hooks",
		Home:    "/Users/buildkite-agent",
		Builds:  "/Users/buildkite-agent/builds",
		Plugins: "/Users/buildkite-agent/plugins",
		Log:     "/var/log/buildkite-agent.log",
	}
}

func preflight(ctx context.Context) error {
	if os.Geteuid() != 0 {
		return errors.New("must run as root (try: sudo -E bksetup install ...)")
	}
	if _, err := shell.Run(ctx, "xcode-select", "-p"); err != nil {
		return errors.New("Xcode command line tools are missing (they provide git); run: xcode-select --install")
	}
	// Homebrew's formula would link its own binary at /usr/local/bin on Intel, or install under /opt/homebrew.
	for _, f := range []string{"/opt/homebrew/bin/buildkite-agent", "/usr/local/Cellar/buildkite-agent"} {
		if _, err := os.Lstat(f); err == nil {
			return fmt.Errorf("buildkite-agent is installed by Homebrew (%s); run brew uninstall buildkite-agent first", f)
		}
	}
	return checkReachable(ctx)
}

func setupSteps(p paths) []steps.Step {
	return []steps.Step{
		steps.Func{
			Desc:    "create user " + agentUser,
			CheckFn: func(context.Context) (bool, error) { return sysuser.Exists(agentUser), nil },
			ApplyFn: func(ctx context.Context) error { return sysuser.Create(ctx, agentUser, p.Home) },
		},
		steps.Func{
			Desc:    "create /usr/local/bin",
			CheckFn: func(context.Context) (bool, error) { return allExist("/usr/local/bin"), nil },
			ApplyFn: func(context.Context) error { return os.MkdirAll("/usr/local/bin", 0o755) },
		},
		unixDirsStep(p),
	}
}

func stopForUpgrade(context.Context) error { return nil }

func serviceSteps(p paths, needsRestart restartWrap, restartPending func() bool) []steps.Step {
	plist := service.Plist(agentUser, p.Bin, p.Cfg, p.Log)
	plistChanged := false
	return []steps.Step{
		needsRestart(steps.Func{
			Desc:    "write " + service.PlistPath,
			CheckFn: func(context.Context) (bool, error) { return sameContent(service.PlistPath, plist), nil },
			ApplyFn: func(context.Context) error {
				plistChanged = true
				return writeFile(service.PlistPath, plist, 0o644, "")
			},
		}),
		steps.Func{
			Desc: "load and start " + service.Label,
			CheckFn: func(ctx context.Context) (bool, error) {
				return !restartPending() && service.Running(ctx), nil
			},
			ApplyFn: func(ctx context.Context) error {
				// launchd only rereads a plist on bootstrap.
				if plistChanged && service.Loaded(ctx) {
					if err := service.Bootout(ctx); err != nil {
						return err
					}
				}
				if !service.Loaded(ctx) {
					return service.Bootstrap(ctx)
				}
				return service.Kickstart(ctx)
			},
		},
	}
}

func agentLogs(_ context.Context, p paths) (string, error) { return logFileSinceStart(p.Log) }

func serviceState(ctx context.Context) (enabled, running bool) {
	return service.Loaded(ctx), service.Running(ctx)
}

func uninstall(ctx context.Context, purge bool) error {
	if os.Geteuid() != 0 {
		return errors.New("must run as root")
	}
	p := hostPaths()
	if service.Loaded(ctx) {
		if err := service.Bootout(ctx); err != nil {
			return err
		}
	}
	if err := removeAll(service.PlistPath, p.Bin, p.CfgDir); err != nil {
		return err
	}
	if !purge {
		return nil
	}
	if err := removeAll(p.Home, p.Log); err != nil {
		return err
	}
	if sysuser.Exists(agentUser) {
		return sysuser.Delete(ctx, agentUser)
	}
	return nil
}
