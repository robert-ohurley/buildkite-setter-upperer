// Package sysuser creates the service account the agent runs as.
package sysuser

import (
	"context"
	"os"
	"os/user"
	"strconv"

	"buildkite-setter-upperer/internal/shell"
)

func Exists(name string) bool {
	_, err := user.Lookup(name)
	return err == nil
}

func CreateLinux(ctx context.Context, name, home string) error {
	_, err := shell.Run(ctx, "useradd", "--system", "--user-group", "--create-home",
		"--home-dir", home, "--shell", "/bin/bash", name)
	return err
}

func DeleteLinux(ctx context.Context, name string) error {
	_, err := shell.Run(ctx, "userdel", name)
	return err
}

// Chown sets path's owner and group to the named user's uid and primary gid.
func Chown(path, name string) error {
	u, err := user.Lookup(name)
	if err != nil {
		return err
	}
	uid, err := strconv.Atoi(u.Uid)
	if err != nil {
		return err
	}
	gid, err := strconv.Atoi(u.Gid)
	if err != nil {
		return err
	}
	return os.Chown(path, uid, gid)
}
