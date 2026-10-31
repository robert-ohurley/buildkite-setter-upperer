package service

import (
	"context"
	"fmt"
	"strings"

	"buildkite-setter-upperer/internal/shell"
)

const UnitPath = "/etc/systemd/system/buildkite-agent.service"

func systemctl(ctx context.Context, args ...string) (string, error) {
	return shell.Run(ctx, "systemctl", args...)
}

func IsActive(ctx context.Context) bool {
	_, err := systemctl(ctx, "is-active", "--quiet", Name)
	return err == nil
}

func IsEnabled(ctx context.Context) bool {
	_, err := systemctl(ctx, "is-enabled", "--quiet", Name)
	return err == nil
}

func DaemonReload(ctx context.Context) error {
	_, err := systemctl(ctx, "daemon-reload")
	return err
}

func Enable(ctx context.Context) error {
	_, err := systemctl(ctx, "enable", Name)
	return err
}

func Restart(ctx context.Context) error {
	_, err := systemctl(ctx, "restart", Name)
	return err
}

func Stop(ctx context.Context) error {
	_, err := systemctl(ctx, "stop", Name)
	return err
}

func Disable(ctx context.Context) error {
	_, err := systemctl(ctx, "disable", Name)
	return err
}

// Logs returns journal output for the unit's current run only.
func Logs(ctx context.Context) (string, error) {
	id, err := systemctl(ctx, "show", "-p", "InvocationID", "--value", Name)
	if err != nil {
		return "", err
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return "", fmt.Errorf("%s has no current invocation", Name)
	}
	return shell.Run(ctx, "journalctl", "--no-pager", "-o", "cat", "_SYSTEMD_INVOCATION_ID="+id)
}
