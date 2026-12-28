// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/instance"
	"github.com/MustardSeedNetworks/roots/pkg/setupcode"
	"github.com/MustardSeedNetworks/roots/pkg/update"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/database"
)

// TestNothingOpensAMixedDataDirectory: an update was cut off while it replaced
// the data, and the database is not there yet. No command may take that for a
// new install, or keep or change what is there.
func TestNothingOpensAMixedDataDirectory(t *testing.T) {
	in := newOpsInstall(t, nil)
	in.plantDatabase("ann")
	dataDir := filepath.Dir(in.dbPath)
	require.NoError(t, os.Remove(in.dbPath))
	in.writeFile(filepath.Join(dataDir, update.MixedName), "{}")
	names := func() []string {
		t.Helper()
		entries, err := os.ReadDir(dataDir)
		require.NoError(t, err)
		list := make([]string, 0, len(entries))
		for _, e := range entries {
			if e.Name() != update.RunLockName {
				list = append(list, e.Name())
			}
		}
		return list
	}
	before := names()

	dir := t.TempDir()
	archive, restored := filepath.Join(dir, "backup.tar.gz"), filepath.Join(dir, "old.tar.gz")
	in.writeFile(restored, "refused before it is read")
	for name, args := range map[string][]string{
		"backup":           {"backup", "-o", archive},
		"compact-database": {"compact-database"},
		"reset-database":   {"reset-database", "--force"},
		"restore":          {"restore", "--yes", restored},
	} {
		code, _, stderr := in.run(args...)
		assert.NotZero(t, code, name)
		assert.Contains(t, stderr, "seed update", name)
	}
	assert.NoFileExists(t, archive)

	_, err := setupHeadless(t.Context(), layout{ConfigPath: in.configPath, DBPath: in.dbPath}, "admin", true,
		setupcode.UpdatesOff, nil)
	require.ErrorIs(t, err, update.ErrStateMixed)

	cfg := config.DefaultConfig()
	cfg.Database.Path = in.dbPath
	err = refuseMixedStart(cfg)
	require.ErrorIs(t, err, update.ErrStateMixed)
	assert.Equal(t, exitNeedsOperator, exitCodeFor(err))
	assert.Equal(t, before, names(), "something was written")
}

// answerAfter answers a question with yes, once during has run.
type answerAfter struct{ during func() }

func (a *answerAfter) Read(p []byte) (int, error) {
	if a.during != nil {
		a.during()
		a.during = nil
	}
	return copy(p, "y\n"), nil
}

// TestCommandsHoldTheInstallWhileTheyAsk: neither seed serve nor an update can
// start behind the question.
func TestCommandsHoldTheInstallWhileTheyAsk(t *testing.T) {
	for _, command := range []string{"reset-database", "restore"} {
		t.Run(command, func(t *testing.T) {
			in, archive := backedUp(t, nil)
			args := []string{command}
			if command == "restore" {
				args = append(args, archive)
			}
			asked := false
			state := newCLIState()
			initCommands(state)
			state.rootCmd.SetArgs(append([]string{"--config", in.configPath, "--workdir", in.workDir}, args...))
			state.rootCmd.SetOut(io.Discard)
			state.rootCmd.SetErr(io.Discard)
			state.rootCmd.SetIn(&answerAfter{during: func() {
				asked = true
				_, err := instance.Acquire(filepath.Dir(in.configPath))
				var held *instance.HeldError
				require.ErrorAs(t, err, &held, "seed serve could start")
				_, err = update.NewRunGuard(filepath.Dir(in.dbPath)).Acquire()
				require.ErrorIs(t, err, update.ErrRunLockHeld, "an update could start")
			}})
			require.NoError(t, state.rootCmd.Execute())
			assert.True(t, asked)

			lock, err := instance.Acquire(filepath.Dir(in.configPath))
			require.NoError(t, err, "the command kept the instance lock")
			require.NoError(t, lock.Release())
			release, err := update.NewRunGuard(filepath.Dir(in.dbPath)).Acquire()
			require.NoError(t, err, "the command kept the run lock")
			release()
		})
	}
}

// TestChangesAreRefusedWhileAnUpdateWouldUndoThem cuts an update that fails and a
// rollback after each step and at the package manager. A command that changes
// the data is refused at every cut from which the next run would put other data
// in place, and let through only where a change stays.
func TestChangesAreRefusedWhileAnUpdateWouldUndoThem(t *testing.T) {
	t.Run("failed update", func(t *testing.T) { cutAndChange(t, false) })
	t.Run("rollback", func(t *testing.T) { cutAndChange(t, true) })
}

func cutAndChange(t *testing.T, rollback bool) {
	t.Helper()
	refused, let := 0, 0
	for step, finished := 1, false; !finished; step++ {
		require.Less(t, step, 500, "the run never ends")
		t.Run(fmt.Sprintf("step %d", step), func(t *testing.T) {
			in, _ := backedUp(t, nil)
			install := &steppedInstall{version: "1.0.0"}
			if rollback {
				require.NoError(t, runToEnd(t, in, install, nil))
				requestRollback(t, in)
			} else {
				install.broken = "1.1.0"
			}
			finished = cutAt(install, step, func(after func()) { _ = runToEnd(t, in, install, after) })

			release, err := layout{ConfigPath: in.configPath, DBPath: in.dbPath}.holdData(toChange)
			if err != nil {
				refused++
				for _, command := range append(tokenCommands(), []string{"reset-database", "--force"}) {
					code, _, stderr := in.run(command...)
					assert.NotZero(t, code, command)
					assert.Contains(t, stderr, "seed update", command)
				}
				return
			}
			release()
			let++
			in.exec(`CREATE TABLE changed_after_the_cut (x)`)
			_, _ = changeUpdater(in, install, nil).Run(t.Context())
			db, err := database.Open(in.dbPath)
			require.NoError(t, err)
			defer func() { _ = db.Close() }()
			var kept int
			require.NoError(t, db.QueryRow(t.Context(),
				`SELECT COUNT(*) FROM sqlite_master WHERE name = 'changed_after_the_cut'`).Scan(&kept))
			assert.Equal(t, 1, kept, "the next run undid the change")
		})
	}
	t.Logf("%d cuts refused, %d let through", refused, let)
	assert.Positive(t, refused)
	assert.Positive(t, let)
}

// steppedInstall is fakeInstall that remembers the installed version, and
// reports each action so that a run can be cut there too.
type steppedInstall struct {
	fakeInstall

	version, broken string
	after           func()
}

func (s *steppedInstall) did() error {
	if s.after != nil {
		s.after()
	}
	return nil
}

func (s *steppedInstall) install(path string) error {
	s.version = strings.TrimPrefix(filepath.Base(path), "seed-")
	return s.did()
}

func (s *steppedInstall) Apply(_ context.Context, path string) error   { return s.install(path) }
func (s *steppedInstall) Reapply(_ context.Context, path string) error { return s.install(path) }
func (s *steppedInstall) Stop(context.Context) error                   { return s.did() }
func (s *steppedInstall) Start(context.Context) error                  { return s.did() }

func changeUpdater(in *opsInstall, install *steppedInstall, after func()) *update.Updater {
	install.after = after
	u := updaterFor(in, testUpdateAccess(in), &install.fakeInstall, install.version)
	u.Method, u.AfterStep, u.HealthTimeout = install, after, 50*time.Millisecond
	u.Health = func(_ context.Context, version string) error {
		if version == install.broken || version != install.version {
			return errors.New("not up")
		}
		return nil
	}
	return u
}

// runToEnd records the outcome of a run that was not cut, as the update verb does.
func runToEnd(t *testing.T, in *opsInstall, install *steppedInstall, after func()) error {
	t.Helper()
	running := install.version
	installed, err := changeUpdater(in, install, after).Run(t.Context())
	require.NoError(t, update.SaveStatus(filepath.Dir(in.dbPath),
		update.StatusFor(time.Now(), running, installed, err)))
	return err
}

// cutAt runs until its step-th change, and reports whether it ended before.
func cutAt(install *steppedInstall, step int, run func(after func())) bool {
	type cut struct{}
	taken := 0
	defer func() {
		install.after = nil
		if r := recover(); r != nil {
			if _, ok := r.(cut); !ok {
				panic(r)
			}
		}
	}()
	run(func() {
		if taken++; taken == step {
			panic(cut{})
		}
	})
	return true
}

// TestCommandsWaitForAnUpdate: while one runs, a command neither reads data that
// is being replaced nor makes a change that is about to be lost.
func TestCommandsWaitForAnUpdate(t *testing.T) {
	in, archive := backedUp(t, nil)
	release, err := update.NewRunGuard(filepath.Dir(in.dbPath)).Acquire()
	require.NoError(t, err)
	before, _ := in.read(in.dbPath)
	output := filepath.Join(t.TempDir(), "new.tar.gz")
	commands := [][]string{
		{"backup", "-o", output}, {"restore", "--yes", archive}, {"reset-database", "--force"}, {"compact-database"},
	}
	for _, args := range commands {
		code, _, stderr := in.run(args...)
		assert.Equal(t, exitRefused, code, "%v", args)
		assert.Contains(t, stderr, "the data is in use by an update", "%v", args)
	}
	after, _ := in.read(in.dbPath)
	assert.Equal(t, before, after)
	assert.NoFileExists(t, output)

	release()
	code, _, stderr := in.run(commands[0]...)
	assert.Zero(t, code, stderr)
}
