// SPDX-License-Identifier: BUSL-1.1

package addresshelper

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/MustardSeedNetworks/roots/pkg/atomicfile"

	"github.com/MustardSeedNetworks/seed/internal/ifapproval"
)

const (
	networkdName = "90-seed.conf"
	// networkdAside is the kept drop-in while another address is on trial: for
	// systemd-networkd the file under /etc would win.
	networkdAside = "90-seed.kept"
	nmPrefix      = "seed-"
	nmSuffix      = ".nmconnection"

	fileMode = 0o600
	// systemd-networkd does not run as root and has to read its drop-ins.
	networkdMode = 0o644
	dirMode      = 0o755

	markPrefix = "seed."
)

// Marks of a file that the helper wrote.
const (
	markInterface = "interface"
	markSource    = "source"
	markSettings  = "settings"
	markHardware  = "hardware"
	markAddress   = "address"
	// markReset is in the note of a reset: every file of the interface has to go.
	markReset = "reset"
	// markEnds is in the file of a trial: when it is over, by [Helper.Uptime].
	markEnds = "ends"
)

// onDHCP is markAddress for DHCP.
const onDHCP = "dhcp"

var (
	errNotOurs  = errors.New("the file is not one that Seed wrote")
	errNotRoots = errors.New("the file does not belong to root alone")
	errUnread   = errors.New("the file could be one that Seed wrote, and was left alone")
)

// folder is a manager's directory under /run or /etc.
type folder struct {
	root *os.Root
	path string
}

// openFolder follows no link below top, and refuses a directory that others
// than its owner may write to.
func (h Helper) openFolder(path string, create bool) (folder, error) {
	top, err := os.OpenRoot(h.path("/"))
	if err != nil {
		return folder{}, err
	}
	defer func() { _ = top.Close() }()
	name := strings.TrimPrefix(path, "/")
	if create {
		if err = makeFolder(top, name); err != nil {
			return folder{}, err
		}
	}
	for part := name; part != "."; part = filepath.Dir(part) {
		info, statErr := top.Lstat(part)
		if statErr != nil {
			return folder{}, statErr
		}
		if !info.IsDir() || !h.owns(info) {
			return folder{}, fmt.Errorf("/%s is not a directory that only its owner can write to", part)
		}
	}
	root, err := top.OpenRoot(name)
	if err != nil {
		return folder{}, err
	}
	return folder{root: root, path: path}, nil
}

// makeFolder creates what is missing of a path. systemd-networkd has to read it,
// whatever the umask is.
func makeFolder(top *os.Root, name string) error {
	if _, err := top.Lstat(name); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if parent := filepath.Dir(name); parent != "." {
		if err := makeFolder(top, parent); err != nil {
			return err
		}
	}
	if err := top.Mkdir(name, dirMode); err != nil {
		return err
	}
	made, err := top.Open(name)
	if err != nil {
		return err
	}
	// Not top.Chmod: older systems do not know its system call, so the units'
	// filter ends a program that uses it.
	return errors.Join(made.Chmod(dirMode), made.Close())
}

func (f folder) close() { _ = f.root.Close() }

// read returns a file that the helper wrote, or [fs.ErrNotExist].
func (f folder) read(name string) (file, error) {
	info, err := f.root.Lstat(name)
	if err != nil {
		return file{}, err
	}
	if !info.Mode().IsRegular() {
		return file{}, fmt.Errorf("%s: %w", filepath.Join(f.path, name), errNotOurs)
	}
	text, err := f.root.ReadFile(name)
	if err != nil {
		return file{}, err
	}
	found := file{path: filepath.Join(f.path, name), text: string(text), marks: marksOf(string(text))}
	if !found.belongs() {
		return file{}, fmt.Errorf("%s: %w", found.path, errNotOurs)
	}
	return found, nil
}

// belongs reports whether the marks are ones that the helper writes, for a file
// in this place. They become parts of paths and commands.
func (f file) belongs() bool {
	iface, source := f.marks[markInterface], f.marks[markSource]
	if ifapproval.CheckLinuxName(iface) != nil {
		return false
	}
	name := filepath.Base(f.path)
	if filepath.Dir(f.path) != notesDir {
		at, known := placesOf(iface, source, name)
		return known && slices.Contains([]string{at.trial, at.kept, at.aside}, f.path)
	}
	about := f.marks[markPath]
	at, known := placesOf(iface, source, about)
	return (name == iface+noteBack || name == iface+noteSystem) && known &&
		slices.Contains([]string{at.trial, at.kept, at.aside}, about)
}

// placesOf are those of the manager that a file of this name is for, false if
// the source cannot be one of its own.
func placesOf(iface, source, name string) (places, bool) {
	if strings.HasSuffix(name, nmSuffix) {
		return nm{iface: iface}.places(), source == automatic ||
			strings.HasSuffix(source, nmSuffix) && slices.Contains(nmDirs(), filepath.Dir(source))
	}
	return networkd{base: source}.places(), isNetworkdFile(source)
}

// file is one that the helper wrote.
type file struct {
	path  string
	text  string
	marks map[string]string
}

// marksOf reads the helper's notes: comments in a drop-in, keys of the section
// [user] in a profile, where NetworkManager would drop comments.
func marksOf(text string) map[string]string {
	marks := map[string]string{}
	for line := range strings.Lines(text) {
		line = strings.TrimPrefix(strings.TrimSpace(line), "# ")
		if key, value, ok := strings.Cut(line, "="); ok && strings.HasPrefix(key, markPrefix) {
			marks[strings.TrimPrefix(key, markPrefix)] = value
		}
	}
	return marks
}

// read returns the helper's file at path. The error is [fs.ErrNotExist] without
// one.
func (h Helper) read(path string) (file, error) {
	dir, err := h.openFolder(filepath.Dir(path), false)
	if err != nil {
		return file{}, err
	}
	defer dir.close()
	return dir.read(filepath.Base(path))
}

// write creates the file or replaces one that the helper wrote.
func (h Helper) write(path, text string, mode os.FileMode) error {
	dir, err := h.openFolder(filepath.Dir(path), true)
	if err != nil {
		return err
	}
	defer dir.close()
	name := filepath.Base(path)
	if _, err = dir.read(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return atomicfile.WriteFileIn(dir.root, name, []byte(text), mode)
}

// remove takes away a file that the helper wrote. None there is no error.
func (h Helper) remove(path string) error {
	dir, err := h.openFolder(filepath.Dir(path), false)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer dir.close()
	name := filepath.Base(path)
	if _, err = dir.read(name); errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	return dir.root.Remove(name)
}

// ours are all files that the helper wrote, for one interface or for all with
// an empty name. It finds them by their marks, so also those of an interface
// that is gone. The error is about files under a name of the helper that could
// not be read, so that those found may not be all.
func (h Helper) ours(iface string) ([]file, error) {
	var found []file
	var unread error
	for _, pattern := range []string{
		"/run/systemd/network/*.network.d/" + networkdName,
		"/etc/systemd/network/*.network.d/" + networkdName,
		"/etc/systemd/network/*.network.d/" + networkdAside,
		nmRun + "/" + nmPrefix + "*" + nmSuffix,
		nmEtc + "/" + nmPrefix + "*" + nmSuffix,
	} {
		paths, err := filepath.Glob(h.path(pattern))
		if err != nil {
			return nil, err
		}
		for _, path := range paths {
			path = h.inside(path)
			one, readErr := h.read(path)
			switch {
			case errors.Is(readErr, errNotOurs) || errors.Is(readErr, fs.ErrNotExist):
			case readErr == nil && (iface == "" || one.marks[markInterface] == iface):
				found = append(found, one)
			case readErr != nil && !forAnother(path, iface):
				unread = errors.Join(unread, fmt.Errorf("%w: %s: %w", errUnread, path, readErr))
			}
		}
	}
	return found, unread
}

// forAnother reports whether the name alone tells that the file is not the
// interface's. That of a drop-in does not say.
func forAnother(path, iface string) bool {
	name := filepath.Base(path)
	return iface != "" && strings.HasSuffix(name, nmSuffix) && name != nmPrefix+iface+nmSuffix
}

func (f file) onTrial() bool { return strings.HasPrefix(f.path, "/run/") }
