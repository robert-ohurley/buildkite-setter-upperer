package logs

import "testing"

func TestSinceStartKeepsOnlyTheLastRun(t *testing.T) {
	text := "Starting buildkite-agent v4.8.0 with PID: 1\n" +
		"Successfully registered agent \"old\" with tags []\n" +
		"Starting buildkite-agent v4.9.0 with PID: 2\n" +
		"failed to register: 401\n"
	got := SinceStart(text)
	if Registered(got) {
		t.Fatalf("registration from an earlier run counted: %q", got)
	}
}

func TestSinceStartWithoutBannerReturnsEverything(t *testing.T) {
	if got := SinceStart("no banner yet\n"); got != "no banner yet\n" {
		t.Fatalf("got %q", got)
	}
}

func TestRegistered(t *testing.T) {
	if !Registered("Starting buildkite-agent v4.9.0 with PID: 2\nSuccessfully registered agent \"box-1\" with tags [queue=linux]\n") {
		t.Fatal("expected registered")
	}
	if Registered("failed to register: 401\n") {
		t.Fatal("expected not registered")
	}
}
