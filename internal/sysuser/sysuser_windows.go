package sysuser

import (
	"context"
	"crypto/rand"
	"encoding/base64"

	"golang.org/x/sys/windows/registry"

	"buildkite-setter-upperer/internal/shell"
)

const hiddenUsersKey = `SOFTWARE\Microsoft\Windows NT\CurrentVersion\Winlogon\SpecialAccounts\UserList`

func powershell(ctx context.Context, env []string, script string) error {
	_, err := shell.RunEnv(ctx, env, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", script)
	return err
}

// Create adds a local user with a random password nobody keeps, and hides it
// from the sign-in screen. The service step sets a fresh password when it
// registers the service.
func Create(ctx context.Context, name string) error {
	pw, err := RandomPassword()
	if err != nil {
		return err
	}
	err = powershell(ctx, []string{"BKSETUP_PASSWORD=" + pw},
		`$p = ConvertTo-SecureString $env:BKSETUP_PASSWORD -AsPlainText -Force; `+
			`New-LocalUser -Name '`+name+`' -Password $p -PasswordNeverExpires -UserMayNotChangePassword `+
			`-Description 'Buildkite agent service account' | Out-Null`)
	if err != nil {
		return err
	}
	k, _, err := registry.CreateKey(registry.LOCAL_MACHINE, hiddenUsersKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	return k.SetDWordValue(name, 0)
}

func SetPassword(ctx context.Context, name, pw string) error {
	return powershell(ctx, []string{"BKSETUP_PASSWORD=" + pw},
		`Set-LocalUser -Name '`+name+`' -Password (ConvertTo-SecureString $env:BKSETUP_PASSWORD -AsPlainText -Force)`)
}

func Delete(ctx context.Context, name string) error {
	if err := powershell(ctx, nil, `Remove-LocalUser -Name '`+name+`'`); err != nil {
		return err
	}
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, hiddenUsersKey, registry.SET_VALUE)
	if err != nil {
		return nil
	}
	defer k.Close()
	k.DeleteValue(name)
	return nil
}

// RandomPassword returns 32 random characters plus a suffix that satisfies the
// default complexity policy (upper, lower, digit, symbol).
func RandomPassword() (string, error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b) + "aZ9!", nil
}

// ApplyACLs runs each ACLCommands entry through icacls.
func ApplyACLs(ctx context.Context, cmds [][]string) error {
	for _, args := range cmds {
		if _, err := shell.Run(ctx, "icacls", args...); err != nil {
			return err
		}
	}
	return nil
}
