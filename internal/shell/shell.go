// Package shell runs external commands.
package shell

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// Run runs name with args and returns stdout. On failure the error includes stderr.
func Run(ctx context.Context, name string, args ...string) (string, error) {
	return RunEnv(ctx, nil, name, args...)
}

// RunEnv is Run with extra KEY=value pairs added to the environment, for
// passing secrets without putting them on the command line.
func RunEnv(ctx context.Context, env []string, name string, args ...string) (string, error) {
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if env != nil {
		cmd.Env = append(os.Environ(), env...)
	}
	if err := cmd.Run(); err != nil {
		return stdout.String(), fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return stdout.String(), nil
}
