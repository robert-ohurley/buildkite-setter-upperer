package platform

import (
	"errors"
	"reflect"
	"testing"
)

func lookPathWith(found ...string) func(string) (string, error) {
	return func(name string) (string, error) {
		for _, f := range found {
			if f == name {
				return "/usr/bin/" + name, nil
			}
		}
		return "", errors.New("not found")
	}
}

func TestInstallCommand(t *testing.T) {
	cases := []struct {
		found []string
		want  []string
	}{
		{[]string{"apt-get"}, []string{"sh", "-c", "apt-get update && DEBIAN_FRONTEND=noninteractive apt-get install -y git"}},
		{[]string{"dnf"}, []string{"dnf", "install", "-y", "git"}},
		{[]string{"apk"}, []string{"apk", "add", "--no-cache", "git"}},
	}
	for _, c := range cases {
		got, err := InstallCommand(lookPathWith(c.found...), "git")
		if err != nil {
			t.Fatalf("%v: %v", c.found, err)
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%v: got %v, want %v", c.found, got, c.want)
		}
	}
}

func TestInstallCommandNoPackageManager(t *testing.T) {
	if _, err := InstallCommand(lookPathWith(), "git"); err == nil {
		t.Fatal("expected error")
	}
}
