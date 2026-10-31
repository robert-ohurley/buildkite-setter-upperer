package main

import (
	"io"
	"strings"
	"testing"
)

func TestParseInstallRequiresQueue(t *testing.T) {
	if _, err := parseInstall([]string{"--spawn", "2"}); err == nil {
		t.Fatal("expected error without --queue")
	}
}

func TestParseInstallDefaults(t *testing.T) {
	o, err := parseInstall([]string{"--queue", "linux"})
	if err != nil {
		t.Fatal(err)
	}
	if o.queue != "linux" || o.name != "%hostname-%spawn" || o.spawn != 1 || o.version != "latest" || o.dryRun {
		t.Fatalf("unexpected defaults: %+v", o)
	}
}

func noInput(t *testing.T) func() (io.Reader, error) {
	return func() (io.Reader, error) {
		t.Fatal("token input should not be read")
		return nil, nil
	}
}

func input(s string) func() (io.Reader, error) {
	return func() (io.Reader, error) { return strings.NewReader(s), nil }
}

func TestResolveTokenPrefersEnv(t *testing.T) {
	got, err := resolveToken("from-env", false, noInput(t))
	if err != nil || got != "from-env" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestResolveTokenReadsInput(t *testing.T) {
	got, err := resolveToken("", false, input("  from-stdin  \n"))
	if err != nil || got != "from-stdin" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestResolveTokenRequiredForRealRun(t *testing.T) {
	if _, err := resolveToken("", false, input("")); err == nil {
		t.Fatal("expected error")
	}
}

func TestResolveTokenDryRunNeedsNoToken(t *testing.T) {
	got, err := resolveToken("", true, noInput(t))
	if err != nil || got == "" {
		t.Fatalf("got %q, %v", got, err)
	}
}
