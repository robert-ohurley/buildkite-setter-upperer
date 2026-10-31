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

func TestCheckDowngrade(t *testing.T) {
	cases := []struct {
		installed, target string
		allow, wantErr    bool
	}{
		{"", "3.100.0", false, false},
		{"4.9.0", "4.9.0", false, false},
		{"3.100.0", "4.9.0", false, false},
		{"4.9.0", "3.100.0", false, true},
		{"4.9.0", "3.100.0", true, false},
	}
	for _, c := range cases {
		err := checkDowngrade(c.installed, c.target, c.allow)
		if (err != nil) != c.wantErr {
			t.Errorf("checkDowngrade(%q, %q, %v) = %v; wantErr %v", c.installed, c.target, c.allow, err, c.wantErr)
		}
	}
}

func TestParseInstallAllowDowngrade(t *testing.T) {
	o, err := parseInstall([]string{"--queue", "linux", "--allow-downgrade"})
	if err != nil || !o.allowDowngrade {
		t.Fatalf("got %+v, %v", o, err)
	}
}
