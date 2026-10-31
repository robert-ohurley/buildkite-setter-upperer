package sysuser

import (
	"context"

	"buildkite-setter-upperer/internal/shell"
)

func Create(ctx context.Context, name, home string) error {
	_, err := shell.Run(ctx, "useradd", "--system", "--user-group", "--create-home",
		"--home-dir", home, "--shell", "/bin/bash", name)
	return err
}

func Delete(ctx context.Context, name string) error {
	_, err := shell.Run(ctx, "userdel", name)
	return err
}
