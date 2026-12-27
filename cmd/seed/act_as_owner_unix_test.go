// SPDX-License-Identifier: BUSL-1.1

//go:build !windows

package main

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/httpserver"
	"github.com/MustardSeedNetworks/roots/pkg/instance"
	"github.com/MustardSeedNetworks/roots/pkg/update"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/paths"
)

const testServiceUID = 12345

// needsRoot goes first in a test, so that one without root skips as a whole.
func needsRoot(t *testing.T) {
	t.Helper()
	if os.Geteuid() != 0 {
		t.Skip("needs root to act as another account")
	}
}

// packagedInstall is an install as a package leaves it: directories of the
// service's account, below one only root can write.
type packagedInstall struct {
	t                         *testing.T
	configDir, workDir, admin string
}

func newPackagedInstall(t *testing.T) packagedInstall {
	t.Helper()
	base := t.TempDir()
	// As /var/lib and /etc, which the account can enter.
	for _, dir := range []string{filepath.Dir(base), base} {
		require.NoError(t, os.Chmod(dir, 0o755))
	}
	p := packagedInstall{
		t: t, configDir: filepath.Join(base, "etc"), workDir: filepath.Join(base, "state"),
		admin: filepath.Join(base, "admin"),
	}
	for _, dir := range []string{p.configDir, p.workDir, p.admin} {
		require.NoError(t, os.Mkdir(dir, 0o700))
	}
	p.giveToService(p.configDir, p.workDir)
	return p
}

func (p packagedInstall) giveToService(paths ...string) {
	p.t.Helper()
	for _, path := range paths {
		require.NoError(p.t, os.Lchown(path, testServiceUID, testServiceUID))
	}
}

// asRoot runs a command the way sudo does.
func (p packagedInstall) asRoot(args ...string) (string, bool) {
	p.t.Helper()
	full := args
	if p.configDir != "" {
		full = append([]string{"--config", filepath.Join(p.configDir, "seed.json")}, args...)
	}
	if args[0] != "reset-config" && args[0] != "serve" {
		full = append(full, "--workdir", p.workDir)
	}
	ctx, cancel := context.WithTimeout(p.t.Context(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], full...)
	cmd.Dir = p.workDir
	cmd.Env = append(os.Environ(), commandEnv+"=1", "HOME="+p.admin)
	out, err := cmd.CombinedOutput()
	require.NoError(p.t, ctx.Err(), "%v did not end: %s", args, out)
	return string(out), err == nil
}

func (p packagedInstall) mustRun(args ...string) {
	p.t.Helper()
	out, ok := p.asRoot(args...)
	require.True(p.t, ok, "%v: %s", args, out)
}

// setUp sets the install up and starts it as far as its database, which it
// returns.
func (p packagedInstall) setUp() string {
	p.t.Helper()
	p.mustRun("setup", "--generate-password", "--updates", "off")
	dbPath := filepath.Join(p.workDir, "data", "seed.db")
	db, err := database.Open(dbPath)
	require.NoError(p.t, err)
	require.NoError(p.t, db.Close())
	left, err := filepath.Glob(dbPath + "*")
	require.NoError(p.t, err)
	p.giveToService(left...)
	return dbPath
}

func ownerUID(t *testing.T, path string) int {
	t.Helper()
	info, err := os.Lstat(path)
	require.NoError(t, err)
	st, ok := info.Sys().(*syscall.Stat_t)
	require.True(t, ok)
	return int(st.Uid)
}

// TestRootCommandsWorkAsTheServiceAccount: what they leave is the service's, or
// it could not start, and the archives are the administrator's.
func TestRootCommandsWorkAsTheServiceAccount(t *testing.T) {
	needsRoot(t)
	for _, elsewhere := range []bool{false, true} {
		t.Run(fmt.Sprintf("behind links of root's=%v", elsewhere), func(t *testing.T) {
			p := newPackagedInstall(t)
			if elsewhere {
				p.moveElsewhere()
			}
			assertLeavesTheServicesFiles(t, p, elsewhere)
		})
	}
}

// moveElsewhere does what an administrator does who keeps the files on another disk.
func (p packagedInstall) moveElsewhere() {
	p.t.Helper()
	for _, dir := range []string{p.configDir, p.workDir} {
		require.NoError(p.t, os.Rename(dir, dir+"-moved"))
		require.NoError(p.t, os.Symlink(dir+"-moved", dir))
	}
}

func assertLeavesTheServicesFiles(t *testing.T, p packagedInstall, linked bool) {
	t.Helper()
	backup, bundle := filepath.Join(p.admin, "backup.tar.gz"), filepath.Join(p.admin, "bundle.tar.gz")
	dbPath := p.setUp()
	aside := filepath.Join(p.configDir, "seed.json.unread-20270101T000000Z")
	require.NoError(t, os.WriteFile(aside, []byte("a later version's"), 0o600))
	p.giveToService(aside)
	p.mustRun("backup", "-o", backup)
	require.NoError(t, os.Remove(aside))
	p.mustRun("compact-database")
	p.mustRun("token", "list")
	p.mustRun("support-bundle", "-o", bundle)
	p.mustRun("reset-database", "--force")
	require.NoFileExists(t, dbPath)
	if linked { // restore writes into no linked folder, whoever made the link (D-SEED-407)
		out, ok := p.asRoot("restore", "--yes", backup)
		require.False(t, ok, out)
		require.Contains(t, out, "the directory is a link; nothing was changed")
		require.NoFileExists(t, dbPath)
	} else {
		p.mustRun("restore", "--yes", backup)
		require.FileExists(t, dbPath)
		require.FileExists(t, aside)
	}
	p.mustRun("reset-config", "--force")
	p.mustRun("update", "--unfinished") // a package asks this before it is removed

	for _, place := range []string{p.configDir, p.workDir} {
		dir, err := filepath.EvalSymlinks(place)
		require.NoError(t, err)
		require.NoError(t, filepath.WalkDir(dir, func(path string, _ fs.DirEntry, err error) error {
			if err == nil {
				assert.Equal(t, testServiceUID, ownerUID(t, path), path)
			}
			return err
		}))
	}
	for _, archive := range []string{backup, bundle} {
		assert.Zero(t, ownerUID(t, archive))
	}
}

// planted is where a service's account puts a link, or a pipe nobody writes to.
type planted struct {
	path   string // below the install's base
	folder bool   // the link leads to a folder
}

// TestRootCommandsFollowNothingTheServicePlanted: its account can put a link, a
// pipe or another path where Seed's files belong. A command then waits for
// nothing, reads and changes nothing that account could not, and leaves no
// half-written archive: at most an empty one, where the account may not remove it.
func TestRootCommandsFollowNothingTheServicePlanted(t *testing.T) {
	needsRoot(t)
	for _, place := range []planted{
		{"state/data/seed.db", false},
		{"state/data", true},
		{"etc/seed.json", false},
		{"etc/credential.key", false},
		{"state/data/update.json", false},
		{"state/data/run.lock", false},
		{"state/certs", true},
		{"state/certs/server.crt", false},
		{"state/logs/seed.log", false},
		{"etc/" + instance.LockFileName, false},
		{"state/data/" + instance.LockFileName, false},
		{"state/data/" + update.MixedName, false},
		// Where an updater keeps its lock and records, had the account no say there.
		{"state/.seed-updating", true},
		{"state/.seed-updating/lock", false},
		{"state/.seed-rollback", true},
		{"state/.seed-rollback/point.json", false},
		{"state/.seed-update-1", true},
		{"state/.seed-update-1/attempt.json", false},
	} {
		for _, pipe := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s,pipe=%v", place.path, pipe), func(t *testing.T) {
				runAround(t, func(p packagedInstall, secret string) { p.plant(place, pipe, secret) })
			})
		}
	}
	t.Run("another path in the config", func(t *testing.T) {
		runAround(t, func(p packagedInstall, secret string) {
			config := filepath.Join(p.configDir, "seed.json")
			raw, err := os.ReadFile(config)
			require.NoError(t, err)
			changed := strings.Replace(string(raw), `"data/seed.db"`, `"`+secret+`"`, 1)
			require.NotEqual(t, string(raw), changed)
			require.NoError(t, os.WriteFile(config, []byte(changed), 0o600))
		})
	})
}

func (p packagedInstall) plant(place planted, pipe bool, secret string) {
	p.t.Helper()
	path := filepath.Join(filepath.Dir(p.workDir), place.path)
	require.NoError(p.t, os.RemoveAll(path))
	if parent := filepath.Dir(path); parent != p.workDir && parent != p.configDir {
		require.NoError(p.t, os.MkdirAll(parent, 0o700))
		p.giveToService(parent)
	}
	switch {
	case pipe:
		require.NoError(p.t, syscall.Mkfifo(path, 0o600))
	case place.folder:
		require.NoError(p.t, os.Symlink(filepath.Dir(secret), path))
	default:
		require.NoError(p.t, os.Symlink(secret, path))
	}
	p.giveToService(path)
}

func runAround(t *testing.T, plant func(p packagedInstall, secret string)) {
	t.Helper()
	p := newPackagedInstall(t)
	p.setUp()
	good, taken := filepath.Join(p.admin, "good.tar.gz"), filepath.Join(p.admin, "taken.tar.gz")
	bundle := filepath.Join(p.admin, "bundle.tar.gz")
	p.mustRun("backup", "-o", good)
	outside := filepath.Join(filepath.Dir(p.admin), "outside")
	require.NoError(t, os.Mkdir(outside, 0o700))
	secret := filepath.Join(outside, "seed.db")
	require.NoError(t, os.WriteFile(secret, []byte(rootsOwn), 0o600))
	plant(p, secret)

	for _, args := range [][]string{
		{"backup", "-o", taken},
		{"support-bundle", "-o", bundle},
		{"status"},
		{"compact-database"},
		{"token", "list"},
		{"reset-database", "--force"},
		{"restore", "--yes", "--paths", "machine", good},
		{"setup", "--generate-password", "--updates", "off"},
	} {
		out, _ := p.asRoot(args...)
		assertNothingOutside(t, out)
		content, err := os.ReadFile(secret)
		require.NoError(t, err, "%v: %s", args, out)
		require.Equal(t, rootsOwn, string(content), "%v: %s", args, out)
		entries, err := os.ReadDir(outside)
		require.NoError(t, err)
		require.Len(t, entries, 1, "%v wrote beside it: %s", args, out)
	}
	for _, archive := range []string{taken, bundle} {
		if info, err := os.Stat(archive); err == nil && info.Size() > 0 {
			assertNothingOutside(t, archiveText(t, archive))
		}
	}
}

const rootsOwn = "root's own"

// assertNothingOutside also knows the piece of a file that a JSON error quotes.
func assertNothingOutside(t *testing.T, out string) {
	t.Helper()
	assert.NotContains(t, out, rootsOwn)
	assert.NotContains(t, out, "invalid character 'r'")
}

func archiveText(t *testing.T, path string) string {
	t.Helper()
	file, err := os.Open(path)
	require.NoError(t, err)
	defer func() { _ = file.Close() }()
	text, err := gzip.NewReader(file)
	require.NoError(t, err)
	data, err := io.ReadAll(text)
	require.NoError(t, err)
	return string(data)
}

// TestRootCommandsNeedTheServicesFolders: a first setup makes the data directory
// for the service, and names a folder that only a package or the administrator
// can make.
func TestRootCommandsNeedTheServicesFolders(t *testing.T) {
	needsRoot(t)
	setup := []string{"setup", "--generate-password", "--updates", "off"}
	t.Run("no data directory yet", func(t *testing.T) {
		p := newPackagedInstall(t)
		p.mustRun(setup...)
		assert.Equal(t, testServiceUID, ownerUID(t, filepath.Join(p.workDir, "data")))
	})
	t.Run("no config directory", func(t *testing.T) {
		p := newPackagedInstall(t)
		require.NoError(t, os.Remove(p.configDir))
		out, ok := p.asRoot(setup...)
		assert.False(t, ok)
		assert.Contains(t, out, p.configDir+" does not exist: install Seed again")
		assert.NoDirExists(t, p.configDir)
	})
}

// TestRootCommandsLeaveNoFolderOfARefusedRestore: on a new machine a refused
// archive changes nothing.
func TestRootCommandsLeaveNoFolderOfARefusedRestore(t *testing.T) {
	needsRoot(t)
	p := newPackagedInstall(t)
	archive := filepath.Join(p.admin, "broken.tar.gz")
	require.NoError(t, os.WriteFile(archive, []byte("not an archive"), 0o600))
	out, ok := p.asRoot("restore", "--yes", archive)
	assert.False(t, ok, out)
	assert.NoDirExists(t, filepath.Join(p.workDir, "data"))
}

// TestRootCommandsLeaveNoFileOfAKnownRefusal: what can be known while the process
// is root leaves no empty archive, which would be in the way of the next try.
func TestRootCommandsLeaveNoFileOfAKnownRefusal(t *testing.T) {
	needsRoot(t)
	const otherUID = testServiceUID + 1
	for name, tc := range map[string]struct {
		commands []string
		// refuse makes the install one that is refused, and returns the way back.
		refuse func(p packagedInstall) func()
		want   string
	}{
		"an update is running": {[]string{"backup"}, func(p packagedInstall) func() {
			// Where roots pkg/update says so, in a folder of root's alone.
			place := filepath.Join(filepath.Dir(p.workDir), ".seed-updating")
			if err := os.Mkdir(place, 0o700); !errors.Is(err, fs.ErrExist) {
				require.NoError(p.t, err)
			}
			lock, err := os.OpenFile(filepath.Join(place, "lock"), os.O_CREATE|os.O_RDWR, 0o600)
			require.NoError(p.t, err)
			require.NoError(p.t, syscall.Flock(int(lock.Fd()), syscall.LOCK_EX))
			return func() { require.NoError(p.t, lock.Close()) }
		}, "update"},
		"an update left the data half replaced": {[]string{"backup"}, func(p packagedInstall) func() {
			mark := filepath.Join(p.workDir, "data", update.MixedName)
			require.NoError(p.t, os.WriteFile(mark, []byte("{}"), 0o600))
			p.giveToService(mark)
			return func() { require.NoError(p.t, os.Remove(mark)) }
		}, "seed update"},
		"owners differ": {[]string{"backup", "support-bundle"}, func(p packagedInstall) func() {
			data := filepath.Join(p.workDir, "data")
			require.NoError(p.t, os.Lchown(data, otherUID, otherUID))
			return func() { p.giveToService(data) }
		}, "do not belong to one account"},
		"nothing installed": {[]string{"backup"}, func(p packagedInstall) func() {
			away := filepath.Join(p.admin, "away")
			require.NoError(p.t, os.Mkdir(away, 0o700))
			places := map[string]string{
				filepath.Join(p.configDir, "seed.json"): filepath.Join(away, "seed.json"),
				filepath.Join(p.workDir, "data"):        filepath.Join(away, "data"),
			}
			for from, to := range places {
				require.NoError(p.t, os.Rename(from, to))
			}
			return func() {
				for from, to := range places {
					require.NoError(p.t, os.Rename(to, from))
				}
			}
		}, "nothing to back up"},
	} {
		for _, command := range tc.commands {
			t.Run(name+", "+command, func(t *testing.T) {
				p := newPackagedInstall(t)
				p.setUp()
				output := filepath.Join(p.admin, "out.tar.gz")
				undo := tc.refuse(p)
				for range 2 {
					out, ok := p.asRoot(command, "-o", output)
					require.False(t, ok, out)
					assert.Contains(t, out, tc.want)
					assert.NoFileExists(t, output)
				}
				undo()
				p.mustRun(command, "-o", output)
			})
		}
	}
}

// TestRootCommandsRestoreAllOrNothing: the certificate and key are in a folder of
// root's, where the service's account can read them and cannot write.
func TestRootCommandsRestoreAllOrNothing(t *testing.T) {
	needsRoot(t)
	p := newPackagedInstall(t)
	p.setUp()
	certs := filepath.Join(filepath.Dir(p.workDir), "certs")
	cert, key := filepath.Join(certs, "seed.crt"), filepath.Join(certs, "seed.key")
	require.NoError(t, os.Mkdir(certs, 0o755))
	require.NoError(t, os.WriteFile(cert, []byte("certificate"), 0o644))
	require.NoError(t, os.WriteFile(key, []byte("key"), 0o640))
	require.NoError(t, os.Lchown(key, 0, testServiceUID))
	configPath := filepath.Join(p.configDir, "seed.json")
	raw, err := os.ReadFile(configPath)
	require.NoError(t, err)
	var doc map[string]any
	require.NoError(t, json.Unmarshal(raw, &doc))
	setPath(doc, "server.cert_file", cert)
	setPath(doc, "server.key_file", key)
	raw, err = json.Marshal(doc)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(configPath, raw, 0o600))
	archive := filepath.Join(p.admin, "backup.tar.gz")
	p.mustRun("backup", "-o", archive)
	require.NoError(t, os.WriteFile(configPath, append(raw, '\n'), 0o600))
	require.NoError(t, os.WriteFile(cert, []byte("renewed certificate"), 0o644))

	state := func() map[string]string {
		found := map[string]string{}
		for _, dir := range []string{p.configDir, p.workDir, certs} {
			require.NoError(t, filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
				if err != nil || entry.IsDir() || entry.Name() == instance.LockFileName {
					found[path] = "" // the lock names whoever held it last
					return err
				}
				content, readErr := os.ReadFile(path)
				found[path] = string(content)
				return readErr
			}))
		}
		return found
	}
	before := state()
	out, ok := p.asRoot("restore", "--yes", archive)
	assert.False(t, ok, out)
	assert.Contains(t, out, "nothing was changed")
	after := state()
	for path, content := range before {
		assert.Equal(t, content, after[path], path)
	}
	for path := range after {
		assert.Contains(t, before, path)
	}
}

// TestRootCommandsServeOnlyRootsInstall: the daemon started as root by hand
// refuses every folder that another account controls, and has created nothing by
// then. A bad --trusted-proxies ends a start that was let through.
func TestRootCommandsServeOnlyRootsInstall(t *testing.T) {
	needsRoot(t)
	const letThrough = "--trusted-proxies"
	serve := func(p packagedInstall, args ...string) string {
		out, ok := p.asRoot(append([]string{"serve", letThrough, "nonsense"}, args...)...)
		require.False(t, ok, out)
		return out
	}
	rootsInstall := func(t *testing.T, content string) packagedInstall {
		p := newPackagedInstall(t)
		require.NoError(t, os.Lchown(p.configDir, 0, 0))
		require.NoError(t, os.Lchown(p.workDir, 0, 0))
		require.NoError(t, os.WriteFile(filepath.Join(p.configDir, "seed.json"), []byte(content), 0o600))
		return p
	}
	// The admin's home is below the install's tree here.
	created := func(t *testing.T, p packagedInstall) []string {
		installed := paths.Resolve(paths.ModeSystem)
		found := everythingIn(t, filepath.Dir(p.workDir))
		for _, dir := range []string{installed.ConfigDir, installed.DataDir, installed.LogDir, installed.CacheDir} {
			found = append(found, everythingIn(t, dir)...)
		}
		return found
	}
	assertRefused := func(t *testing.T, p packagedInstall, folder string, args ...string) {
		before := created(t, p)
		out := serve(p, args...)
		assert.Contains(
			t,
			out,
			folder+" is under the control of another account (user id "+strconv.Itoa(testServiceUID)+")",
		)
		assert.Contains(t, out, serviceStartHint(runtime.GOOS))
		assert.NotContains(t, out, letThrough+":")
		assert.Equal(t, before, created(t, p))
	}

	t.Run("a config folder of the service's", func(t *testing.T) {
		p := newPackagedInstall(t)
		assertRefused(t, p, p.configDir)
	})
	t.Run("started in a folder of the service's", func(t *testing.T) {
		p := rootsInstall(t, `{"version":2}`)
		p.giveToService(p.workDir)
		assertRefused(t, p, filepath.Join(p.workDir, "certs"))
		assert.Contains(t, serve(p), "Without --cert-dir")
	})
	t.Run("a certificate of root's own, whosever --cert-dir is", func(t *testing.T) {
		p := rootsInstall(t, `{"version":2,"server":{"cert_file":"/etc/a.crt","key_file":"/etc/a.key"}}`)
		folder := filepath.Join(t.TempDir(), "theirs")
		require.NoError(t, os.Mkdir(folder, 0o700))
		p.giveToService(folder)
		assert.Contains(t, serve(p, "--cert-dir", folder), letThrough+":")
	})
	for name, content := range map[string]string{
		"database":    `{"version":2,"database":{"path":"FOLDER/seed.db"}}`,
		"log":         `{"version":2,"logging":{"file":"FOLDER/seed.log"}}`,
		"certificate": `{"version":2,"server":{"cert_file":"FOLDER/a.crt","key_file":"/etc/a.key"}}`,
		"key":         `{"version":2,"server":{"cert_file":"/etc/a.crt","key_file":"FOLDER/a.key"}}`,
		"vendor list": `{"version":2,"networkDiscovery":{"oui_file_path":"FOLDER/oui.txt"}}`,
	} {
		t.Run("a "+name+" in a folder of the service's", func(t *testing.T) {
			folder := filepath.Join(t.TempDir(), "theirs")
			require.NoError(t, os.Mkdir(folder, 0o700))
			p := rootsInstall(t, strings.ReplaceAll(content, "FOLDER", folder))
			p.giveToService(folder)
			assertRefused(t, p, folder)
		})
	}
	for _, flag := range []string{"--data-dir", "--cert-dir"} {
		t.Run(flag+" of the service's", func(t *testing.T) {
			p := rootsInstall(t, `{"version":2}`)
			folder := filepath.Join(filepath.Dir(p.workDir), "theirs")
			require.NoError(t, os.Mkdir(folder, 0o700))
			p.giveToService(folder)
			assertRefused(t, p, folder, flag, folder)
		})
	}
	t.Run("--interface-policy-file of the service's", func(t *testing.T) {
		p := rootsInstall(t, `{"version":2}`)
		folder := filepath.Join(filepath.Dir(p.workDir), "theirs")
		require.NoError(t, os.Mkdir(folder, 0o700))
		p.giveToService(folder)
		assertRefused(t, p, folder, "--interface-policy-file", filepath.Join(folder, "interfaces"))
	})
	t.Run("a home of the service's", func(t *testing.T) {
		p := rootsInstall(t, `{"version":2}`)
		p.giveToService(p.admin)
		assertRefused(t, p, p.admin)
	})
	for name, file := range map[string]string{
		"config":             "etc/seed.json",
		"lock":               "etc/" + instance.LockFileName,
		"credential key":     "etc/" + config.KeyringFileName,
		"database":           "state/data/seed.db",
		"log":                "state/logs/seed.log",
		"certificate":        "state/certs/" + httpserver.DefaultCertFileName,
		"key":                "state/certs/" + httpserver.DefaultKeyFileName,
		"vendor list":        "state/data/oui.txt",
		"interface approval": "state/interfaces",
	} {
		t.Run("a "+name+" file of the service's in root's folder", func(t *testing.T) {
			p := rootsInstall(t, `{"version":2}`)
			path := filepath.Join(filepath.Dir(p.workDir), file)
			require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
			require.NoError(t, os.WriteFile(path, []byte("{}"), 0o600))
			p.giveToService(path)
			assertRefused(t, p, path,
				"--cert-dir", filepath.Join(p.workDir, "certs"),
				"--interface-policy-file", filepath.Join(p.workDir, "interfaces"))
		})
	}
	t.Run("a link that the service made", func(t *testing.T) {
		p := rootsInstall(t, `{"version":2}`)
		theirs, roots := filepath.Join(filepath.Dir(p.workDir), "theirs"), filepath.Join(p.admin, "data")
		for _, dir := range []string{theirs, roots} {
			require.NoError(t, os.Mkdir(dir, 0o700))
		}
		link := filepath.Join(theirs, "data")
		require.NoError(t, os.Symlink(roots, link))
		p.giveToService(theirs, link)
		assertRefused(t, p, link, "--data-dir", link)
	})
	for _, variable := range []string{"SEED_CONFIG_PATH", "SEED_TLS_CERT_FILE", "SEED_TLS_KEY_FILE"} {
		t.Run(variable+" in a folder of the service's", func(t *testing.T) {
			p := rootsInstall(t, `{"version":2}`)
			folder := filepath.Join(filepath.Dir(p.workDir), "theirs")
			require.NoError(t, os.Mkdir(folder, 0o700))
			p.giveToService(folder)
			t.Setenv(variable, filepath.Join(folder, "file"))
			if variable == "SEED_CONFIG_PATH" {
				p.configDir = "" // no --config, which would win
			}
			assertRefused(t, p, folder)
		})
	}
	t.Run("a new install of root's", func(t *testing.T) {
		p := rootsInstall(t, `{"version":2}`)
		require.NoError(t, os.Remove(filepath.Join(p.configDir, "seed.json")))
		p.admin = filepath.Join(p.admin, "new")
		before := created(t, p)
		assert.Contains(t, serve(p), letThrough+":")
		assert.Equal(t, before, created(t, p))
	})
	t.Run("as launchd starts the macOS package", func(t *testing.T) {
		plist, err := os.ReadFile(filepath.Join("..", "..", "deploy", "launchd", "com.seed.plist"))
		require.NoError(t, err)
		assert.NotContains(t, string(plist), "<key>UserName</key>")
		home := regexp.MustCompile(`<key>HOME</key>\s*<string>([^<]+)</string>`).FindSubmatch(plist)
		require.Len(t, home, 2)
		p := rootsInstall(t, `{"version":2}`)
		p.configDir, p.admin = "", string(home[1])
		assert.Contains(t, serve(p), letThrough+":")
	})
	t.Run("root's own", func(t *testing.T) {
		out := serve(rootsInstall(t, `{"version":2}`))
		assert.Contains(t, out, letThrough+":")
		assert.NotContains(t, out, "Warning")
	})
	t.Run("root's, shared with everyone", func(t *testing.T) {
		p := rootsInstall(t, `{"version":2}`)
		require.NoError(t, os.Chmod(p.workDir, 0o777))
		out := serve(p)
		assert.Contains(t, out, letThrough+":")
		assert.Equal(t, 1, strings.Count(out, "can act as root through Seed"), out)
		assert.Contains(t, out, p.workDir)
	})
}

func everythingIn(t *testing.T, dir string) []string {
	t.Helper()
	var found []string
	require.NoError(t, filepath.WalkDir(dir, func(path string, _ fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) && path == dir {
			return nil
		}
		found = append(found, path)
		return err
	}))
	return found
}
