// Package service manages the buildkite-agent systemd unit.
package service

import (
	"context"
	"fmt"
	"strings"

	"buildkite-setter-upperer/internal/shell"
)

const (
	Name     = "buildkite-agent"
	UnitPath = "/etc/systemd/system/buildkite-agent.service"
)

// Unit is upstream's packaged unit
// (packaging/linux/root/usr/share/buildkite-agent/systemd/buildkite-agent.service)
// with only ExecStart changed.
func Unit(binPath, cfgPath string) []byte {
	return []byte(fmt.Sprintf(`[Unit]
Description=Buildkite Agent
Documentation=https://buildkite.com/agent
After=syslog.target
After=network.target

[Service]
Type=simple
User=buildkite-agent
Environment=HOME=/var/lib/buildkite-agent
ExecStart=%s start --config %s
RestartSec=5
Restart=on-failure
RestartForceExitStatus=SIGPIPE
TimeoutStartSec=10
TimeoutStopSec=0
KillMode=process

[Install]
WantedBy=multi-user.target
`, binPath, cfgPath))
}

// Registered reports whether agent logs show a successful registration.
func Registered(logs string) bool {
	return strings.Contains(logs, "Successfully registered agent")
}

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
