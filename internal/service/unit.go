// Package service installs and controls the OS service that runs the agent.
package service

import "fmt"

const Name = "buildkite-agent"

// Unit is upstream's packaged systemd unit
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
