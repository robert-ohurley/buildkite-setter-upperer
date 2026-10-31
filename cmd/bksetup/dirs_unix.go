//go:build linux || darwin

package main

import (
	"context"
	"os"

	"buildkite-setter-upperer/internal/steps"
	"buildkite-setter-upperer/internal/sysuser"
)

func unixDirsStep(p paths) steps.Step {
	want := []string{p.CfgDir, p.Hooks, p.Builds, p.Plugins}
	if p.Log != "" {
		want = append(want, p.Log)
	}
	return steps.Func{
		Desc:    "create directories",
		CheckFn: func(context.Context) (bool, error) { return allExist(want...), nil },
		ApplyFn: func(context.Context) error {
			// Config and hooks stay root owned so jobs can't rewrite them.
			for _, d := range []string{p.CfgDir, p.Hooks} {
				if err := os.MkdirAll(d, 0o755); err != nil {
					return err
				}
			}
			for _, d := range []string{p.Home, p.Builds, p.Plugins} {
				if err := os.MkdirAll(d, 0o755); err != nil {
					return err
				}
				if err := sysuser.Chown(d, agentUser); err != nil {
					return err
				}
			}
			if p.Log == "" {
				return nil
			}
			f, err := os.OpenFile(p.Log, os.O_CREATE|os.O_WRONLY, 0o644)
			if err != nil {
				return err
			}
			f.Close()
			return sysuser.Chown(p.Log, agentUser)
		},
	}
}
