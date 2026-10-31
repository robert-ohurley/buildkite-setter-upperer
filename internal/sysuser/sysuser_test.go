package sysuser

import (
	"reflect"
	"testing"
)

func TestFreeIDSkipsUsedUIDsAndGIDs(t *testing.T) {
	users := "_www 70\nroot 0\n_taken 400\n"
	groups := "staff 20\n_other 401\n"
	got, err := FreeID(400, 499, users, groups)
	if err != nil {
		t.Fatal(err)
	}
	if got != 402 {
		t.Fatalf("got %d, want 402", got)
	}
}

func TestFreeIDExhausted(t *testing.T) {
	if _, err := FreeID(400, 401, "a 400\nb 401\n"); err == nil {
		t.Fatal("expected error")
	}
}

func TestACLCommands(t *testing.T) {
	got := ACLCommands(`C:\ProgramData\BuildkiteAgent`, "buildkite-agent",
		[]string{`C:\ProgramData\BuildkiteAgent\builds`}, []string{`C:\ProgramData\BuildkiteAgent\buildkite-agent.log`})
	want := [][]string{
		{`C:\ProgramData\BuildkiteAgent`, "/inheritance:r", "/grant:r", "*S-1-5-32-544:(OI)(CI)F", "/grant:r", "*S-1-5-18:(OI)(CI)F", "/grant:r", "buildkite-agent:(OI)(CI)RX"},
		{`C:\ProgramData\BuildkiteAgent\builds`, "/grant:r", "buildkite-agent:(OI)(CI)M"},
		{`C:\ProgramData\BuildkiteAgent\buildkite-agent.log`, "/grant:r", "buildkite-agent:M"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
}
