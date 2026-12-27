// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/release"
	"github.com/MustardSeedNetworks/roots/pkg/securedir"
	"github.com/MustardSeedNetworks/roots/pkg/update"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/api"
	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/license/licensetest"
)

// rolledBack is an install whose older state was just put back, and the
// directory holding the state it replaced.
func rolledBack(t *testing.T, since string) (*opsInstall, *updateAccess, string) {
	t.Helper()
	in, _ := backedUp(t, nil)
	older, _ := in.read(in.dbPath)
	in.exec(since)
	replaced, _ := in.read(in.dbPath)
	current := filepath.Join(t.TempDir(), "current")
	in.writeFile(filepath.Join(current, filepath.Base(in.dbPath)), replaced)
	in.writeFile(in.dbPath, older)
	return in, &updateAccess{
		layout: layout{DBPath: in.dbPath, ConfigPath: in.configPath},
		log:    slog.New(slog.DiscardHandler),
	}, current
}

func TestRollbackKeepsTheStricterAccess(t *testing.T) {
	in, u, current := rolledBack(t, `UPDATE users SET is_active = 0 WHERE username = 'bob';
		INSERT INTO audit_log (action, user, timestamp) VALUES ('user.deactivated', 'ann', 't1');
		UPDATE users SET password_hash = 'hash-new' WHERE username = 'ann'`)
	require.NoError(t, u.keepAccess(t.Context(), current, filepath.Dir(in.dbPath)))
	assert.Equal(t, "ann:hash-new:true bob:hash-bob:false", in.accounts())
	assert.Empty(t, u.notice)
	assert.Equal(t, []string{"user.deactivated", "access.current_kept"}, in.auditActions())

	// A rollback cut short runs the step again, and removes what it left.
	left := filepath.Join(filepath.Dir(filepath.Dir(in.dbPath)), ".seed-read-1")
	in.writeFile(filepath.Join(left, "seed.db"), "everything")
	require.NoError(t, u.keepAccess(t.Context(), current, filepath.Dir(in.dbPath)))
	assert.Equal(t, "ann:hash-new:true bob:hash-bob:false", in.accounts())
	assert.NoDirExists(t, left)
}

// When the newer data could not be kept, the hook reads the live folder, which
// holds the only copy of it. A Seed that was killed left its log there.
func TestRollbackOnlyReadsTheLiveData(t *testing.T) {
	const since = `UPDATE users SET is_active = 0 WHERE username = 'bob'`
	for name, killed := range map[string]bool{"after a clean stop": false, "with a log": true} {
		t.Run(name, func(t *testing.T) {
			in, u, live := rolledBack(t, since)
			if killed {
				db, err := database.Open(in.dbPath)
				require.NoError(t, err)
				_, err = db.Exec(t.Context(), since)
				require.NoError(t, err)
				older, _ := in.read(in.dbPath)
				for _, suffix := range []string{"", "-wal"} {
					data, found := in.read(in.dbPath + suffix)
					require.True(t, found, suffix)
					in.writeFile(filepath.Join(live, filepath.Base(in.dbPath)+suffix), data)
				}
				require.NoError(t, db.Close())
				in.writeFile(in.dbPath, older)
				in.exec(`UPDATE users SET is_active = 1 WHERE username = 'bob'`)
			}
			before := snapshot(t, live)
			require.Equal(t, killed, len(before) == 2)

			require.NoError(t, u.keepAccess(t.Context(), live, filepath.Dir(in.dbPath)))

			assert.Equal(t, before, snapshot(t, live))
			assert.Contains(t, in.accounts(), "bob:hash-bob:false")
			assert.Empty(t, u.notice)
		})
	}
}

// snapshot is every file in dir, with when it was last changed.
func snapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	files := map[string]string{}
	for _, entry := range entries {
		info, infoErr := entry.Info()
		require.NoError(t, infoErr)
		data, readErr := os.ReadFile(filepath.Join(dir, entry.Name()))
		require.NoError(t, readErr)
		files[entry.Name()] = info.ModTime().String() + " " + string(data)
	}
	return files
}

func TestRollbackWithoutAReadableCurrentState(t *testing.T) {
	for name, prepare := range map[string]func(t *testing.T, current string) string{
		"none was kept": func(*testing.T, string) string { return "" },
		"it is damaged": func(t *testing.T, current string) string {
			t.Helper()
			require.NoError(t, os.WriteFile(filepath.Join(current, "seed.db"),
				[]byte(strings.Repeat("damaged ", 1000)), 0o600))
			return current
		},
	} {
		t.Run(name, func(t *testing.T) {
			in, u, current := rolledBack(t, `UPDATE users SET is_active = 0 WHERE username = 'bob'`)
			require.NoError(t, u.keepAccess(t.Context(), prepare(t, current), filepath.Dir(in.dbPath)))
			require.EqualError(t, u.extend(t.Context(), &update.Updater{})(), noticeAccessUnreadable)
			assert.Equal(t, "ann:hash-ann:true bob:hash-bob:true", in.accounts())
		})
	}
}

// TestRollbackStepTwiceWithALaterState: a second run with what was saved since
// the first adds to it, and keeps the first one's warning.
func TestRollbackStepTwiceWithALaterState(t *testing.T) {
	in, u, current := rolledBack(t, `UPDATE users SET is_active = 0 WHERE username = 'bob'`)
	dataDir := filepath.Dir(in.dbPath)
	require.NoError(t, u.keepAccess(t.Context(), current, dataDir))
	require.NoError(t, u.keepAccess(t.Context(), "", dataDir))
	assert.Equal(t, noticeAccessUnreadable, u.notice)
	assert.Zero(t, in.validTokens())

	later := filepath.Join(t.TempDir(), "later")
	raw, _ := in.read(in.dbPath)
	in.exec(`UPDATE users SET password_hash = 'hash-later' WHERE username = 'ann'`)
	changed, _ := in.read(in.dbPath)
	in.writeFile(filepath.Join(later, filepath.Base(in.dbPath)), changed)
	in.writeFile(in.dbPath, raw)
	require.NoError(t, u.keepAccess(t.Context(), later, dataDir))
	assert.Equal(t, "ann:hash-later:true bob:hash-bob:false", in.accounts())
	assert.Equal(t, noticeAccessUnreadable, u.notice, "the first run's warning was lost, or repeated")
}

// TestRollbackStepTwiceKeepsWhatTheFirstTightened: after a rollback that was cut
// short, the second run is given the live data directory. One that still allows
// what the first run took away does not bring it back, and is left as it was.
func TestRollbackStepTwiceKeepsWhatTheFirstTightened(t *testing.T) {
	in, u, current := rolledBack(t, `UPDATE users SET is_active = 0 WHERE username = 'bob';
		UPDATE api_tokens SET revoked_at = 't1'`)
	live := filepath.Join(t.TempDir(), "live")
	liveDB := filepath.Join(live, filepath.Base(in.dbPath))
	looser, _ := in.read(in.dbPath)
	in.writeFile(liveDB, looser)

	prepared := filepath.Dir(in.dbPath)
	require.NoError(t, u.keepAccess(t.Context(), current, prepared))
	require.NoError(t, u.keepAccess(t.Context(), live, prepared))
	assert.Equal(t, "ann:hash-ann:true bob:hash-bob:false", in.accounts())
	assert.Zero(t, in.validTokens())

	after, _ := in.read(liveDB)
	assert.Equal(t, looser, after, "the live database was changed")
	files, err := os.ReadDir(live)
	require.NoError(t, err)
	assert.Len(t, files, 1, "something was left in the live data directory")
}

// TestRollbackRefusesWhenTheCopyCannotBeChanged: the older release must not
// start with revoked access working again.
func TestRollbackRefusesWhenTheCopyCannotBeChanged(t *testing.T) {
	in, u, current := rolledBack(t, `UPDATE users SET is_active = 0 WHERE username = 'bob'`)
	in.exec(`CREATE TRIGGER refuse BEFORE UPDATE ON users BEGIN SELECT RAISE(ABORT, 'refused'); END`)
	require.Error(t, u.keepAccess(t.Context(), current, filepath.Dir(in.dbPath)))
	assert.Equal(t, "ann:hash-ann:true bob:hash-bob:true", in.accounts(), "a failed step changed something")
}

// fakeInstall stands in for the package manager and the service. The updater,
// its rollback point and its state copies are the real ones.
type fakeInstall struct {
	// onReapply runs in place of reinstalling the previous release.
	onReapply func()
	applyErr  error
}

func (*fakeInstall) Name() string                            { return "test" }
func (*fakeInstall) Asset(version, _ string) (string, error) { return "seed-" + version, nil }
func (f *fakeInstall) Apply(context.Context, string) error   { return f.applyErr }
func (*fakeInstall) Stop(context.Context) error              { return nil }
func (*fakeInstall) Start(context.Context) error             { return nil }
func (*fakeInstall) Down(context.Context) (bool, error)      { return false, nil }
func (*fakeInstall) Restarts(context.Context) (int, error)   { return 0, nil }
func (*fakeInstall) Latest(context.Context) (string, error)  { return "v1.1.0", nil }
func (*fakeInstall) Verify(string, string, string) error     { return nil }
func (*fakeInstall) Open(context.Context, string, string) (io.ReadCloser, error) {
	return nil, errors.New("not used")
}

func (f *fakeInstall) Reapply(context.Context, string) error {
	if f.onReapply != nil {
		f.onReapply()
	}
	return nil
}

func (*fakeInstall) Fetch(_ context.Context, _ release.Source, _, asset, dir string) (string, error) {
	path := filepath.Join(dir, asset)
	return path, os.WriteFile(path, []byte(asset), 0o600)
}

// updaterFor is Seed's updater over in, running version, with install doing
// what a package manager would.
func updaterFor(in *opsInstall, u *updateAccess, install *fakeInstall, version string) *update.Updater {
	product := api.UpdateProduct()
	// An update on macOS writes out the installed files. A Seed on this Mac is not the test's.
	product.DarwinBinary, product.LaunchdLabel = filepath.Join(filepath.Dir(in.configPath), "seed"), "seed.test"
	updater := &update.Updater{
		Product: product, Verifier: install, Source: install, Method: install,
		DataDir: filepath.Dir(in.dbPath), LockDir: filepath.Dir(in.configPath), Running: version, GOARCH: "amd64",
		Health: func(context.Context, string) error { return nil }, Log: u.log,
	}
	_ = u.extend(context.Background(), updater)
	return updater
}

func testUpdateAccess(in *opsInstall) *updateAccess {
	return &updateAccess{
		layout: layout{DBPath: in.dbPath, ConfigPath: in.configPath},
		log:    slog.New(slog.DiscardHandler),
	}
}

const accessSinceUpdate = `UPDATE users SET is_active = 0 WHERE username = 'bob';
	UPDATE users SET password_hash = 'hash-new' WHERE username = 'ann';
	UPDATE api_tokens SET revoked_at = 't1'`

const accessKept = "ann:hash-new:true bob:hash-bob:false"

func (in *opsInstall) validTokens() int {
	in.t.Helper()
	db, err := database.Open(in.dbPath)
	require.NoError(in.t, err)
	defer func() { _ = db.Close() }()
	var n int
	require.NoError(in.t, db.QueryRow(in.t.Context(),
		`SELECT COUNT(*) FROM api_tokens WHERE revoked_at IS NULL`).Scan(&n))
	return n
}

func requestRollback(t *testing.T, in *opsInstall) {
	t.Helper()
	require.NoError(t, update.SaveRequest(filepath.Dir(in.dbPath), update.Request{
		Action: update.ActionRollback, Trigger: update.TriggerRequest, RequestedAt: time.Now(), By: "ann",
		Version: "1.0.0",
	}))
}

// TestUpdaterRollbackKeepsAccess goes through the updater, first straight and
// then cut short after the older state was put back, as by a power cut.
func TestUpdaterRollbackKeepsAccess(t *testing.T) {
	for _, cutShort := range []bool{false, true} {
		t.Run(fmt.Sprintf("cut short %v", cutShort), func(t *testing.T) {
			in, _ := backedUp(t, nil)
			install := &fakeInstall{}
			u := testUpdateAccess(in)
			_, err := updaterFor(in, u, install, "1.0.0").Run(t.Context())
			require.NoError(t, err)
			in.exec(accessSinceUpdate)
			requestRollback(t, in)

			if cutShort {
				install.onReapply = func() { panic("power cut") }
				require.Panics(t, func() { _, _ = updaterFor(in, u, install, "1.1.0").Run(t.Context()) })
				install.onReapply = nil
			}
			installed, err := updaterFor(in, testUpdateAccess(in), install, "1.1.0").Run(t.Context())
			require.NoError(t, err)
			assert.Equal(t, "1.0.0", installed)
			assert.Equal(t, accessKept, in.accounts())
			assert.Zero(t, in.validTokens())
		})
	}
}

// undoneUpdate updates in, calls since when the new version is up, and undoes the
// update: because it fails, or because somebody asks for it.
func undoneUpdate(t *testing.T, in *opsInstall, fails bool, since func()) {
	t.Helper()
	install := &fakeInstall{}
	updater := updaterFor(in, testUpdateAccess(in), install, "1.0.0")
	updater.HealthTimeout = time.Second
	updater.Health = func(_ context.Context, version string) error {
		if version == "1.0.0" {
			return nil
		}
		since()
		if fails {
			return errors.New("not up")
		}
		return nil
	}
	_, err := updater.Run(t.Context())
	if fails {
		require.ErrorIs(t, err, update.ErrRolledBack)
		return
	}
	require.NoError(t, err)
	requestRollback(t, in)
	_, err = updaterFor(in, testUpdateAccess(in), install, "1.1.0").Run(t.Context())
	require.NoError(t, err)
}

// TestUpdaterRollbackKeepsTheLicense: with the database in the license's folder,
// the license there is the current one after an undone and after a failed update.
func TestUpdaterRollbackKeepsTheLicense(t *testing.T) {
	for _, before := range []string{"", "before"} {
		for _, fails := range []bool{false, true} {
			t.Run(fmt.Sprintf("had one %v, failed %v", before != "", fails), func(t *testing.T) {
				in, _ := backedUp(t, nil)
				file := licensetest.Path(filepath.Dir(in.dbPath))
				if before != "" {
					in.writeFile(file, before)
				}
				undoneUpdate(t, in, fails, func() { in.writeFile(file, "since") })
				got, _ := in.read(file)
				assert.Equal(t, "since", got)
			})
		}
	}
}

// TestUpdaterRollbackCutShortAtTheAccessStep: the step itself is cut short, so
// nothing of it was saved, and the second run does it whole.
func TestUpdaterRollbackCutShortAtTheAccessStep(t *testing.T) {
	in, _ := backedUp(t, nil)
	install, u := &fakeInstall{}, testUpdateAccess(in)
	_, err := updaterFor(in, u, install, "1.0.0").Run(t.Context())
	require.NoError(t, err)
	in.exec(accessSinceUpdate)
	requestRollback(t, in)

	cut := updaterFor(in, u, install, "1.1.0")
	cut.AfterRestore = func(context.Context, string, string) error { panic("power cut") }
	require.Panics(t, func() { _, _ = cut.Run(t.Context()) })
	_, err = updaterFor(in, u, install, "1.1.0").Run(t.Context())
	require.NoError(t, err)
	assert.Equal(t, accessKept, in.accounts())
}

// TestFailedUpdateKeepsAccess: what an administrator did while the new release
// was coming up survives its undoing.
func TestFailedUpdateKeepsAccess(t *testing.T) {
	in, _ := backedUp(t, nil)
	install, u := &fakeInstall{}, testUpdateAccess(in)
	updater := updaterFor(in, u, install, "1.0.0")
	updater.HealthTimeout = time.Second
	changed := false
	updater.Health = func(_ context.Context, version string) error {
		if version == "1.0.0" {
			return nil
		}
		if !changed {
			changed = true
			in.exec(accessSinceUpdate)
		}
		return errors.New("not up")
	}
	_, err := updater.Run(t.Context())
	require.ErrorIs(t, err, update.ErrRolledBack)
	assert.Equal(t, accessKept, in.accounts())
	assert.Zero(t, in.validTokens())
}

// TestFailedUpdateGivesTheErasedSecretBack: the new version erased a secret at
// its start and then did not come up. The older one still asks for its code.
func TestFailedUpdateGivesTheErasedSecretBack(t *testing.T) {
	in, _ := backedUp(t, nil)
	in.exec(`UPDATE users SET totp_enabled = 1, totp_secret = 'OLDSECRET' WHERE username = 'ann'`)
	install, u := &fakeInstall{}, testUpdateAccess(in)
	updater := updaterFor(in, u, install, "1.0.0")
	updater.HealthTimeout = time.Second
	updater.Health = func(_ context.Context, version string) error {
		if version == "1.0.0" {
			return nil
		}
		in.exec(`UPDATE users SET totp_secret = NULL WHERE username = 'ann'`)
		return errors.New("not up")
	}
	_, err := updater.Run(t.Context())
	require.ErrorIs(t, err, update.ErrRolledBack)

	db, err := database.Open(in.dbPath)
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	secret, enabled, err := db.GetTOTP(t.Context(), "ann")
	require.NoError(t, err)
	assert.True(t, enabled)
	assert.Equal(t, "OLDSECRET", secret)
}

// TestRollbackNamesNewAuthenticatorApps: the version gone back to may not be able
// to open a secret stored after the update.
func TestRollbackNamesNewAuthenticatorApps(t *testing.T) {
	in, u, current := rolledBack(
		t,
		`UPDATE users SET totp_enabled = 1, totp_secret = 'enc:v1:x' WHERE username = 'bob'`,
	)
	require.NoError(t, u.keepAccess(t.Context(), current, filepath.Dir(in.dbPath)))
	assert.Equal(t, fmt.Sprintf(noticeTwoFactorNew, "bob"), u.notice)
}

// TestFailedRollbackKeepsAccessChanges: the older version does not come up, and
// what an administrator did meanwhile is there when the newer one is back.
func TestFailedRollbackKeepsAccessChanges(t *testing.T) {
	in, _ := backedUp(t, nil)
	install := &fakeInstall{}
	_, err := updaterFor(in, testUpdateAccess(in), install, "1.0.0").Run(t.Context())
	require.NoError(t, err)
	in.exec(`INSERT INTO users (username, password_hash, role, created_at, updated_at)
		VALUES ('dan', 'hash-dan', 'admin', 't1', 't1')`)
	requestRollback(t, in)

	updater := updaterFor(in, testUpdateAccess(in), install, "1.1.0")
	updater.HealthTimeout = time.Second
	changed := false
	updater.Health = func(_ context.Context, version string) error {
		if version == "1.1.0" {
			return nil
		}
		if !changed {
			changed = true
			in.exec(
				accessSinceUpdate + `; INSERT INTO audit_log (action, user, timestamp) VALUES ('user.deactivated', 'ann', 't2')`,
			)
		}
		return errors.New("not up")
	}
	_, err = updater.Run(t.Context())
	require.ErrorContains(t, err, "1.1.0 was restored")
	assert.Equal(t, accessKept+" dan:hash-dan:true", in.accounts())
	assert.Zero(t, in.validTokens())
	assert.Contains(t, in.auditActions(), "user.deactivated")
	assert.Contains(t, in.auditActions(), "access.changes_kept")
}

// TestRollbackCutAtEveryStep stops a rollback after each change it makes, lets
// the host start Seed on what is there, and then runs the updater again. Seed
// either finds access as strict as it is now or does not start, and the second
// run always finishes.
func TestRollbackCutAtEveryStep(t *testing.T) {
	t.Run("in one step", func(t *testing.T) { cutRollbackAtEveryStep(t, func(*testing.T, string) {}) })
	t.Run("entry by entry", func(t *testing.T) { cutRollbackAtEveryStep(t, ownAttribute) })
}

func cutRollbackAtEveryStep(t *testing.T, prepare func(t *testing.T, dataDir string)) {
	t.Helper()
	refused := 0
	for step, finished := 1, false; !finished; step++ {
		require.Less(t, step, 500, "the rollback never ends")
		t.Run(fmt.Sprintf("step %d", step), func(t *testing.T) {
			in, _ := backedUp(t, nil)
			install := &fakeInstall{}
			_, err := updaterFor(in, testUpdateAccess(in), install, "1.0.0").Run(t.Context())
			require.NoError(t, err)
			in.exec(accessSinceUpdate)
			requestRollback(t, in)
			prepare(t, filepath.Dir(in.dbPath))

			reinstalled := false
			install.onReapply = func() { reinstalled = true }
			finished = rollbackCutAt(t, in, install, step)
			if !startFindsCurrentAccess(t, in) {
				refused++
			}
			if !finished {
				finishRollback(t, in, install, reinstalled)
			}
		})
	}
	t.Logf("%d starts refused", refused)
}

// rollbackCutAt runs the rollback up to its step-th change, and reports whether
// it ended before that.
func rollbackCutAt(t *testing.T, in *opsInstall, install *fakeInstall, step int) bool {
	t.Helper()
	type cut struct{}
	updater, taken := updaterFor(in, testUpdateAccess(in), install, "1.1.0"), 0
	updater.AfterStep = func() {
		if taken++; taken == step {
			panic(cut{})
		}
	}
	defer func() {
		if r := recover(); r != nil {
			require.IsType(t, cut{}, r)
		}
	}()
	_, err := updater.Run(t.Context())
	require.NoError(t, err)
	return true
}

// startFindsCurrentAccess checks what Seed would start on now, and reports
// whether it starts at all.
func startFindsCurrentAccess(t *testing.T, in *opsInstall) bool {
	t.Helper()
	if err := update.CheckState(api.UpdateProduct(), filepath.Dir(in.dbPath)); err != nil {
		require.ErrorContains(t, err, "seed update")
		return false
	}
	require.FileExists(t, in.dbPath, "Seed would start as a new install")
	assert.Equal(t, accessKept, in.accounts())
	assert.Zero(t, in.validTokens())
	return true
}

// finishRollback is the next run, on the release the cut left installed.
func finishRollback(t *testing.T, in *opsInstall, install *fakeInstall, reinstalled bool) {
	t.Helper()
	dataDir, running := filepath.Dir(in.dbPath), "1.1.0"
	if reinstalled {
		running = "1.0.0"
	}
	unfinished := update.Unfinished(api.UpdateProduct(), dataDir, securedir.Options{})
	installed, err := updaterFor(in, testUpdateAccess(in), install, running).Run(t.Context())
	switch {
	case unfinished:
		require.NoError(t, err)
		assert.Equal(t, "1.0.0", installed)
	case reinstalled: // only the tidying was cut
		require.ErrorIs(t, err, update.ErrHeld)
	default: // nothing was replaced yet
		require.ErrorIs(t, err, update.ErrNotNewer)
	}
	assert.False(t, update.Unfinished(api.UpdateProduct(), dataDir, securedir.Options{}))
	assert.True(t, startFindsCurrentAccess(t, in))
}

// TestRollbackLeavesALinkedDatabaseAlone: the updater copies a link as a link,
// so the database behind it was never replaced.
func TestRollbackLeavesALinkedDatabaseAlone(t *testing.T) {
	in, u, current := rolledBack(t, `UPDATE users SET is_active = 0 WHERE username = 'bob'`)
	target := filepath.Join(t.TempDir(), "elsewhere.db")
	require.NoError(t, os.Rename(in.dbPath, target))
	if err := os.Symlink(target, in.dbPath); err != nil {
		t.Skipf("no links here: %v", err)
	}
	before, _ := in.read(target)
	dataDir := filepath.Dir(in.dbPath)
	require.NoError(t, u.keepAccess(t.Context(), current, dataDir))
	require.NoError(t, u.forwardAccess(t.Context(), current, current, dataDir))
	after, _ := in.read(target)
	assert.Equal(t, before, after)
	assert.Empty(t, u.notice)
}
