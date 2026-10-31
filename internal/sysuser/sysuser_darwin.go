package sysuser

import (
	"context"
	"os"
	"strconv"

	"buildkite-setter-upperer/internal/shell"
)

// Create adds a hidden service user and same-named group with dscl. The id is
// below 500, and Password "*" means the account has no password and can't log in.
func Create(ctx context.Context, name, home string) error {
	users, err := shell.Run(ctx, "dscl", ".", "-list", "/Users", "UniqueID")
	if err != nil {
		return err
	}
	groups, err := shell.Run(ctx, "dscl", ".", "-list", "/Groups", "PrimaryGroupID")
	if err != nil {
		return err
	}
	id, err := FreeID(400, 499, users, groups)
	if err != nil {
		return err
	}
	ids := strconv.Itoa(id)
	group, user := "/Groups/"+name, "/Users/"+name
	for _, args := range [][]string{
		{"-create", group},
		{"-create", group, "PrimaryGroupID", ids},
		{"-create", group, "Password", "*"},
		{"-create", user},
		{"-create", user, "UniqueID", ids},
		{"-create", user, "PrimaryGroupID", ids},
		{"-create", user, "UserShell", "/bin/bash"},
		{"-create", user, "NFSHomeDirectory", home},
		{"-create", user, "RealName", "Buildkite Agent"},
		{"-create", user, "Password", "*"},
		{"-create", user, "IsHidden", "1"},
	} {
		if _, err := shell.Run(ctx, "dscl", append([]string{"."}, args...)...); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(home, 0o755); err != nil {
		return err
	}
	return Chown(home, name)
}

func Delete(ctx context.Context, name string) error {
	if _, err := shell.Run(ctx, "dscl", ".", "-delete", "/Users/"+name); err != nil {
		return err
	}
	_, err := shell.Run(ctx, "dscl", ".", "-delete", "/Groups/"+name)
	return err
}
