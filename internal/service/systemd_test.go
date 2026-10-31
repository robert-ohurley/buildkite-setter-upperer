package service

import "testing"

func TestUnit(t *testing.T) {
	got := Unit("/usr/local/bin/buildkite-agent", "/etc/buildkite-agent/buildkite-agent.cfg")
	want := `[Unit]
Description=Buildkite Agent
Documentation=https://buildkite.com/agent
After=syslog.target
After=network.target

[Service]
Type=simple
User=buildkite-agent
Environment=HOME=/var/lib/buildkite-agent
ExecStart=/usr/local/bin/buildkite-agent start --config /etc/buildkite-agent/buildkite-agent.cfg
RestartSec=5
Restart=on-failure
RestartForceExitStatus=SIGPIPE
TimeoutStartSec=10
TimeoutStopSec=0
KillMode=process

[Install]
WantedBy=multi-user.target
`
	if string(got) != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestRegistered(t *testing.T) {
	logs := "starting\nSuccessfully registered agent \"box-1\" with tags [queue=linux]\n"
	if !Registered(logs) {
		t.Fatal("expected registered")
	}
	if Registered("starting\nfailed to register: 401\n") {
		t.Fatal("expected not registered")
	}
}
