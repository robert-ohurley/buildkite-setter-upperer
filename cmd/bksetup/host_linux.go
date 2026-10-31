package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"

	"buildkite-setter-upperer/internal/platform"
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
		Home:    "/var/lib/buildkite-agent",
		Builds:  "/var/lib/buildkite-agent/builds",
		Plugins: "/var/lib/buildkite-agent/plugins",
	}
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
	return checkReachable(ctx)
}

func setupSteps(p paths) []steps.Step {
	return []steps.Step{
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
			ApplyFn: func(ctx context.Context) error { return sysuser.Create(ctx, agentUser, p.Home) },
		},
		unixDirsStep(p),
	}
}

func stopForUpgrade(context.Context) error { return nil }

func serviceSteps(p paths, needsRestart restartWrap, restartPending func() bool) []steps.Step {
	unit := service.Unit(p.Bin, p.Cfg)
	return []steps.Step{
		needsRestart(steps.Func{
			Desc:    "write " + service.UnitPath,
			CheckFn: func(context.Context) (bool, error) { return sameContent(service.UnitPath, unit), nil },
			ApplyFn: func(context.Context) error { return writeFile(service.UnitPath, unit, 0o644, "") },
		}),
		steps.Func{
			Desc: "enable and start " + service.Name,
			CheckFn: func(ctx context.Context) (bool, error) {
				return !restartPending() && service.IsEnabled(ctx) && service.IsActive(ctx), nil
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
}

func agentLogs(ctx context.Context, _ paths) (string, error) { return service.Logs(ctx) }

func serviceState(ctx context.Context) (enabled, running bool) {
	return service.IsEnabled(ctx), service.IsActive(ctx)
}

func uninstall(ctx context.Context, purge bool) error {
	if os.Geteuid() != 0 {
		return errors.New("must run as root")
	}
	p := hostPaths()
	if _, err := os.Stat(service.UnitPath); err == nil {
		if err := service.Stop(ctx); err != nil {
			return err
		}
		if err := service.Disable(ctx); err != nil {
			return err
		}
	}
	if err := removeAll(service.UnitPath, p.Bin, p.CfgDir); err != nil {
		return err
	}
	if err := service.DaemonReload(ctx); err != nil {
		return err
	}
	if !purge {
		return nil
	}
	if err := removeAll(p.Home); err != nil {
		return err
	}
	if sysuser.Exists(agentUser) {
		return sysuser.Delete(ctx, agentUser)
	}
	return nil
}
