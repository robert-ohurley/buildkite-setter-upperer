package service

import (
	"context"
	"strings"

	"buildkite-setter-upperer/internal/shell"
)

const PlistPath = "/Library/LaunchDaemons/" + Label + ".plist"

const target = "system/" + Label

func launchctl(ctx context.Context, args ...string) (string, error) {
	return shell.Run(ctx, "launchctl", args...)
}

func Loaded(ctx context.Context) bool {
	_, err := launchctl(ctx, "print", target)
	return err == nil
}

func Running(ctx context.Context) bool {
	out, err := launchctl(ctx, "print", target)
	return err == nil && strings.Contains(out, "state = running")
}

// Bootstrap loads the daemon; RunAtLoad starts it.
func Bootstrap(ctx context.Context) error {
	if _, err := launchctl(ctx, "enable", target); err != nil {
		return err
	}
	_, err := launchctl(ctx, "bootstrap", "system", PlistPath)
	return err
}

func Bootout(ctx context.Context) error {
	_, err := launchctl(ctx, "bootout", target)
	return err
}

func Kickstart(ctx context.Context) error {
	_, err := launchctl(ctx, "kickstart", "-k", target)
	return err
}
