// SPDX-License-Identifier: BUSL-1.1

package addresshelper

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/MustardSeedNetworks/seed/internal/ifaddress"
)

const markPath = "path"

func (h Helper) owns(info fs.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && int(stat.Uid) == h.owner && info.Mode().Perm()&0o022 == 0
}

// lock lets one helper work at a time, whoever started it.
func (h Helper) lock() (func(), error) {
	dir, err := h.openFolder(notesDir, true)
	if err != nil {
		return nil, err
	}
	defer dir.close()
	opened, err := dir.root.OpenFile("lock", os.O_CREATE|os.O_RDWR, fileMode)
	if err != nil {
		return nil, err
	}
	if err = unix.Flock(int(opened.Fd()), unix.LOCK_EX); err != nil {
		_ = opened.Close()
		return nil, fmt.Errorf("wait for another change: %w", err)
	}
	return func() { _ = opened.Close() }, nil
}

// note keeps the marks of a file that is about to go, without its text, which
// may have a password.
func (h Helper) note(iface, kind string, marks map[string]string, path string) error {
	var b strings.Builder
	for _, key := range slices.Sorted(maps.Keys(marks)) {
		fmt.Fprintf(&b, "%s%s=%s\n", markPrefix, key, marks[key])
	}
	fmt.Fprintf(&b, "%s%s=%s\n", markPrefix, markPath, path)
	return h.write(filepath.Join(notesDir, iface+kind), b.String(), fileMode)
}

func (h Helper) readNote(iface, kind string) (file, error) {
	noted, err := h.read(filepath.Join(notesDir, iface+kind))
	noted.path = noted.marks[markPath]
	return noted, err
}

func (h Helper) removeNote(iface, kind string) error {
	return h.remove(filepath.Join(notesDir, iface+kind))
}

// rename moves a file of the helper within its directory. None there is no
// error.
func (h Helper) rename(from, to string) error {
	dir, err := h.openFolder(filepath.Dir(from), false)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer dir.close()
	if _, err = dir.read(filepath.Base(from)); errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	if err = dir.root.Rename(filepath.Base(from), filepath.Base(to)); err != nil {
		return err
	}
	opened, err := dir.root.Open(".")
	if err != nil {
		return err
	}
	defer func() { _ = opened.Close() }()
	return opened.Sync()
}

// secondsLeft is zero when the timer has run out, or cannot be asked.
func (h Helper) secondsLeft(ctx context.Context, iface string) (int, error) {
	out, err := h.Run(ctx, "systemctl", "show", "--value", "-p", "ActiveState", "-p", "ActiveEnterTimestampMonotonic",
		revertTimer(iface))
	if err != nil {
		return 0, err
	}
	uptime, err := h.Uptime()
	if err != nil || !strings.Contains(out, "active\n") || strings.Contains(out, "inactive\n") {
		return 0, err
	}
	for line := range strings.Lines(out) {
		if started, parseErr := strconv.ParseInt(strings.TrimSpace(line), 10, 64); parseErr == nil {
			left := time.Duration(started)*time.Microsecond + ifaddress.Trial - uptime
			return max(0, int(left/time.Second)), nil
		}
	}
	return 0, nil
}
