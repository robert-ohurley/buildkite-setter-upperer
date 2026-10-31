package main

import (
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

func TestResolveTokenPrefersEnv(t *testing.T) {
	got, err := resolveToken("from-env", []byte(`token="from-cfg"`), strings.NewReader("from-stdin\n"))
	if err != nil || got != "from-env" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestResolveTokenFallsBackToExistingConfig(t *testing.T) {
	got, err := resolveToken("", []byte(`token="from-cfg"`), strings.NewReader("from-stdin\n"))
	if err != nil || got != "from-cfg" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestResolveTokenReadsStdin(t *testing.T) {
	got, err := resolveToken("", nil, strings.NewReader("  from-stdin  \n"))
	if err != nil || got != "from-stdin" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestResolveTokenEmptyStdinErrors(t *testing.T) {
	if _, err := resolveToken("", nil, strings.NewReader("")); err == nil {
		t.Fatal("expected error")
	}
}
