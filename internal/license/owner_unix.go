// SPDX-License-Identifier: BUSL-1.1

//go:build !windows

package license

import (
	"fmt"
	"os"
	"os/user"
	"strconv"
	"syscall"
)

// DirOwner is the account that owns dir, by number when it has no name.
func DirOwner(dir string) (Owner, error) {
	info, err := os.Stat(dir)
	if err != nil {
		return Owner{}, fmt.Errorf("read the license directory: %w", err)
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return Owner{}, fmt.Errorf("read the owner of %s", dir)
	}
	owner := Owner{UID: int(st.Uid), Name: strconv.FormatUint(uint64(st.Uid), 10)}
	if u, lookupErr := user.LookupId(owner.Name); lookupErr == nil {
		owner.Name = u.Username
	}
	return owner, nil
}
