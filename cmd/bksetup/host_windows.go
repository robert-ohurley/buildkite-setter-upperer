package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"golang.org/x/sys/windows"

	"buildkite-setter-upperer/internal/service"
	"buildkite-setter-upperer/internal/shell"
	"buildkite-setter-upperer/internal/steps"
	"buildkite-setter-upperer/internal/sysuser"
)

// cfgOwner is empty on Windows: the cfg inherits the data dir's ACL, which
// gives the agent user read access.
const cfgOwner = ""

const serviceAccount = `.\` + agentUser

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func programDir() string {
	return filepath.Join(envOr("ProgramFiles", `C:\Program Files`), "Buildkite Agent")
}

// wrapperPath is the copy of bksetup.exe that SCM runs as the service.
func wrapperPath() string { return filepath.Join(programDir(), "bksetup.exe") }

func hostPaths() paths {
	data := filepath.Join(envOr("ProgramData", `C:\ProgramData`), "BuildkiteAgent")
	return paths{
		Bin:     filepath.Join(programDir(), "buildkite-agent.exe"),
		CfgDir:  data,
		Cfg:     filepath.Join(data, "buildkite-agent.cfg"),
		Hooks:   filepath.Join(data, "hooks"),
		Home:    data,
		Builds:  filepath.Join(data, "builds"),
		Plugins: filepath.Join(data, "plugins"),
		Log:     filepath.Join(data, "buildkite-agent.log"),
	}
}

func preflight(ctx context.Context) error {
	if !windows.GetCurrentProcessToken().IsElevated() {
		return errors.New("must run from an elevated (Administrator) prompt")
	}
	return checkReachable(ctx)
}

func setupSteps(p paths) []steps.Step {
	return []steps.Step{
		steps.Func{
			Desc: "install git",
			CheckFn: func(context.Context) (bool, error) {
				// The installer updates the machine PATH, not this process's, so also look where it installs.
				_, err := exec.LookPath("git")
				return err == nil || allExist(filepath.Join(envOr("ProgramFiles", `C:\Program Files`), "Git", "cmd", "git.exe")), nil
			},
			ApplyFn: func(ctx context.Context) error {
				if _, err := exec.LookPath("winget"); err != nil {
					return errors.New("winget not found; install Git for Windows from https://git-scm.com/download/win and re-run")
				}
				_, err := shell.Run(ctx, "winget", "install", "--id", "Git.Git", "-e", "--silent", "--scope", "machine",
					"--accept-source-agreements", "--accept-package-agreements")
				return err
			},
		},
		steps.Func{
			Desc:    "create user " + agentUser,
			CheckFn: func(context.Context) (bool, error) { return sysuser.Exists(agentUser), nil },
			ApplyFn: func(ctx context.Context) error { return sysuser.Create(ctx, agentUser) },
		},
		steps.Func{
			Desc: "create directories",
			CheckFn: func(context.Context) (bool, error) {
				return allExist(programDir(), p.Hooks, p.Builds, p.Plugins, p.Log), nil
			},
			ApplyFn: func(ctx context.Context) error {
				for _, d := range []string{programDir(), p.Hooks, p.Builds, p.Plugins} {
					if err := os.MkdirAll(d, 0o755); err != nil {
						return err
					}
				}
				f, err := os.OpenFile(p.Log, os.O_CREATE|os.O_WRONLY, 0o644)
				if err != nil {
					return err
				}
				f.Close()
				return sysuser.ApplyACLs(ctx, sysuser.ACLCommands(p.CfgDir, agentUser,
					[]string{p.Builds, p.Plugins}, []string{p.Log}))
			},
		},
	}
}

// stopForUpgrade stops the service: Windows won't replace a running executable.
func stopForUpgrade(context.Context) error {
	if !service.Exists() {
		return nil
	}
	return service.Stop(3 * time.Minute)
}

func serviceSteps(p paths, needsRestart restartWrap, restartPending func() bool) []steps.Step {
	return []steps.Step{
		needsRestart(steps.Func{
			Desc: "install service wrapper " + wrapperPath(),
			CheckFn: func(context.Context) (bool, error) {
				self, err := os.Executable()
				if err != nil {
					return false, err
				}
				b, err := os.ReadFile(self)
				if err != nil {
					return false, err
				}
				return sameContent(wrapperPath(), b), nil
			},
			ApplyFn: func(ctx context.Context) error {
				self, err := os.Executable()
				if err != nil {
					return err
				}
				b, err := os.ReadFile(self)
				if err != nil {
					return err
				}
				if err := stopForUpgrade(ctx); err != nil {
					return err
				}
				return writeFile(wrapperPath(), b, 0o755, "")
			},
		}),
		steps.Func{
			Desc:    "register service " + service.Name,
			CheckFn: func(context.Context) (bool, error) { return service.Exists(), nil },
			ApplyFn: func(ctx context.Context) error {
				// The password is set here and then forgotten; SCM keeps its own copy.
				pw, err := sysuser.RandomPassword()
				if err != nil {
					return err
				}
				if err := sysuser.SetPassword(ctx, agentUser, pw); err != nil {
					return err
				}
				if err := service.GrantServiceLogon(agentUser); err != nil {
					return err
				}
				return service.Create(wrapperPath(), serviceAccount, pw, "service-run")
			},
		},
		steps.Func{
			Desc: "start service " + service.Name,
			CheckFn: func(context.Context) (bool, error) {
				return !restartPending() && service.Running(), nil
			},
			ApplyFn: func(context.Context) error {
				if err := service.Stop(3 * time.Minute); err != nil {
					return err
				}
				return service.Start()
			},
		},
	}
}

func agentLogs(_ context.Context, p paths) (string, error) { return logFileSinceStart(p.Log) }

func serviceState(context.Context) (enabled, running bool) {
	return service.Exists(), service.Running()
}

func uninstall(ctx context.Context, purge bool) error {
	if !windows.GetCurrentProcessToken().IsElevated() {
		return errors.New("must run from an elevated (Administrator) prompt")
	}
	p := hostPaths()
	if service.Exists() {
		if err := service.Stop(3 * time.Minute); err != nil {
			return err
		}
		if err := service.Delete(); err != nil {
			return err
		}
	}
	if err := removeAll(programDir(), p.Cfg, p.Hooks, p.Log); err != nil {
		return err
	}
	if !purge {
		return nil
	}
	if err := removeAll(p.CfgDir); err != nil {
		return err
	}
	if sysuser.Exists(agentUser) {
		return sysuser.Delete(ctx, agentUser)
	}
	return nil
}
