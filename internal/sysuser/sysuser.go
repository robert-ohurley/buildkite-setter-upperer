// Package sysuser creates the service account the agent runs as.
package sysuser

import (
	"fmt"
	"os"
	"os/user"
	"strconv"
	"strings"
)

func Exists(name string) bool {
	_, err := user.Lookup(name)
	return err == nil
}

// FreeID returns the lowest id in [lo, hi] not used in any of the
// `dscl . -list /Users UniqueID`-style listings ("name id" per line).
func FreeID(lo, hi int, listings ...string) (int, error) {
	used := map[int]bool{}
	for _, l := range listings {
		for _, line := range strings.Split(l, "\n") {
			f := strings.Fields(line)
			if len(f) != 2 {
				continue
			}
			if id, err := strconv.Atoi(f[1]); err == nil {
				used[id] = true
			}
		}
	}
	for id := lo; id <= hi; id++ {
		if !used[id] {
			return id, nil
		}
	}
	return 0, fmt.Errorf("no free id between %d and %d", lo, hi)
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
