package database

import (
	"context"
	"database/sql"
	"fmt"
	"io"

	"modernc.org/sqlite"

	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// Progress is told what a long change to the database is doing, and that it
// gets on. An update waits for a new release for as long as it does, and undoes
// one that is silent for a minute. The instance lock is one.
type Progress interface {
	SetStarting(step string) error
	Advance()
}

// beginStep names the next step. The step goes ahead when that fails.
func beginStep(ctx context.Context, p Progress, step string) {
	if p == nil {
		return
	}
	logging.GetLogger().InfoContext(ctx, "Changing the database before the start", "step", step)
	if err := p.SetStarting(step); err != nil {
		logging.GetLogger().WarnContext(ctx,
			"Could not say what the start is doing, so an update does not wait for this step", "step", step, "error", err)
	}
}

func advance(p Progress) {
	if p != nil {
		p.Advance()
	}
}

// reportRows has the only connection of handle tell p of each row it writes,
// until the function it returns is called, and has it call saving before each
// commit. It costs about a quarter more processor time, which is why no handle
// Seed serves from has it.
func reportRows(ctx context.Context, handle *sql.DB, p Progress, saving func()) (func(), error) {
	if p == nil {
		return func() {}, nil
	}
	set := func(row sqlite.PreUpdateHookFn, commit sqlite.CommitHookFn) error {
		conn, err := handle.Conn(ctx)
		if err != nil {
			return fmt.Errorf("follow the change to the database: %w", err)
		}
		defer func() { _ = conn.Close() }()
		return conn.Raw(func(driverConn any) error {
			registerer, ok := driverConn.(sqlite.HookRegisterer)
			if !ok {
				return fmt.Errorf("follow the change to the database: %T takes no hook", driverConn)
			}
			registerer.RegisterPreUpdateHook(row)
			registerer.RegisterCommitHook(commit)
			return nil
		})
	}
	commit := func() int32 {
		saving()
		return 0 // go ahead
	}
	if err := set(func(sqlite.SQLitePreUpdateData) { p.Advance() }, commit); err != nil {
		return nil, err
	}
	return func() { _ = set(nil, nil) }, nil
}

// syncedAtOnce is how much of a file is written before it goes to the disk. A
// slow disk behind a lot of memory would otherwise have all of it left at the
// end, in one call that says nothing.
const syncedAtOnce = 64 * megabyte

// reportWrites writes to file, has it reach the disk a part at a time, and
// tells p of each write and each part.
type reportWrites struct {
	file interface {
		io.Writer
		Sync() error
	}
	p        Progress
	unsynced int
}

func (r *reportWrites) Write(b []byte) (int, error) {
	n, err := r.file.Write(b)
	if n > 0 {
		advance(r.p)
	}
	r.unsynced += n
	if err != nil || r.unsynced < syncedAtOnce {
		return n, err
	}
	r.unsynced = 0
	if err = r.file.Sync(); err != nil {
		return n, err
	}
	advance(r.p)
	return n, nil
}
