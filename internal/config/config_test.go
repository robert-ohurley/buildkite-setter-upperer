package config

import (
	"reflect"
	"testing"
)

func TestTagsRequiresQueue(t *testing.T) {
	if _, err := Tags("", ""); err == nil {
		t.Fatal("expected error for empty queue")
	}
}

func TestTagsPutsQueueFirstThenExtra(t *testing.T) {
	got, err := Tags("linux", "os=linux, arch=amd64")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"queue=linux", "os=linux", "arch=amd64"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestTagsRejectsQueueInExtra(t *testing.T) {
	if _, err := Tags("linux", "queue=other"); err == nil {
		t.Fatal("expected error when extra tags set queue")
	}
}

func TestTagsRejectsMalformedExtra(t *testing.T) {
	if _, err := Tags("linux", "nokey"); err == nil {
		t.Fatal("expected error for tag without '='")
	}
}

func TestRender(t *testing.T) {
	got, err := Render(Agent{
		Token:       "abc123",
		Name:        "%hostname-%spawn",
		Tags:        []string{"queue=linux", "os=linux"},
		Spawn:       2,
		BuildPath:   "/var/lib/buildkite-agent/builds",
		HooksPath:   "/etc/buildkite-agent/hooks",
		PluginsPath: "/var/lib/buildkite-agent/plugins",
	})
	if err != nil {
		t.Fatal(err)
	}
	want := `# Managed by bksetup. Changes are overwritten on the next install.
token="abc123"
name="%hostname-%spawn"
tags="queue=linux,os=linux"
spawn=2
build-path="/var/lib/buildkite-agent/builds"
hooks-path="/etc/buildkite-agent/hooks"
plugins-path="/var/lib/buildkite-agent/plugins"
`
	if string(got) != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestRenderRejectsUnsafeValues(t *testing.T) {
	for _, tok := range []string{"", "a\"b", "a\nb"} {
		if _, err := Render(Agent{Token: tok, Name: "n", Tags: []string{"queue=q"}, Spawn: 1}); err == nil {
			t.Errorf("token %q: expected error", tok)
		}
	}
}

func TestTokenFromConfig(t *testing.T) {
	cfg := []byte("# comment\nname=\"x\"\ntoken=\"secret\"\n")
	if got := TokenFromConfig(cfg); got != "secret" {
		t.Fatalf("got %q", got)
	}
	if got := TokenFromConfig([]byte("name=\"x\"\n")); got != "" {
		t.Fatalf("got %q, want empty", got)
	}
}
