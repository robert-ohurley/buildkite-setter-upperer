// Package platform detects host facilities such as the package manager.
package platform

import "errors"

// InstallCommand returns the command that installs pkg with the first package
// manager found on PATH.
func InstallCommand(lookPath func(string) (string, error), pkg string) ([]string, error) {
	switch {
	case found(lookPath, "apt-get"):
		return []string{"sh", "-c", "apt-get update && DEBIAN_FRONTEND=noninteractive apt-get install -y " + pkg}, nil
	case found(lookPath, "dnf"):
		return []string{"dnf", "install", "-y", pkg}, nil
	case found(lookPath, "apk"):
		return []string{"apk", "add", "--no-cache", pkg}, nil
	}
	return nil, errors.New("no supported package manager found (apt-get, dnf, apk)")
}

func found(lookPath func(string) (string, error), name string) bool {
	_, err := lookPath(name)
	return err == nil
}
