package database_test

// D-SEED-21 (seed#2692) reports lastStatus and lastPolledAt as null on the
// targets page after successful polls. UpdateLastPoll had no test against the
// real table at all -- internal/polling/snmp exercises it through a fake
// storage, which records whatever it is handed and so cannot fail on the SQL
// -- and the poller only logs the error it returns. These cases close that
// hole: they read the columns back through the same query the API serves from.

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/polling"
)

// lastPollTarget returns a DB holding one target to poll.
func lastPollTarget(t *testing.T) (*database.DB, *polling.Target) {
	t.Helper()

	db, cleanup := testDB(t)
	t.Cleanup(cleanup)

	target := &polling.Target{
		ClientID: database.DefaultClientID, Name: "core-switch",
		IPAddress: "10.51.200.1", SNMPVersion: "v2c", PollIntervalSec: 60,
		Enabled: true, CollectorChain: []string{"sys_info"},
	}
	if err := db.PollingTargets().Create(context.Background(), target); err != nil {
		t.Fatalf("create target: %v", err)
	}
	return db, target
}

// TestUpdateLastPollRecordsASuccess is the row's claim, against the real table.
func TestUpdateLastPollRecordsASuccess(t *testing.T) {
	db, target := lastPollTarget(t)
	ctx := context.Background()

	if err := db.PollingTargets().UpdateLastPoll(ctx, target.ClientID, target.ID, "ok", ""); err != nil {
		t.Fatalf("UpdateLastPoll: %v", err)
	}

	got, err := db.PollingTargets().Get(ctx, database.DefaultClientID, target.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.LastStatus != "ok" {
		t.Errorf("lastStatus = %q, want ok", got.LastStatus)
	}
	if got.LastPolledAt.IsZero() {
		t.Error("lastPolledAt is the zero time, want the poll's timestamp")
	}
	if got.LastError != "" {
		t.Errorf("lastError = %q, want empty after a success", got.LastError)
	}
	if !got.LastSuccessAt.Equal(got.LastPolledAt) {
		t.Errorf("lastSuccessAt = %v, want the successful poll's time %v", got.LastSuccessAt, got.LastPolledAt)
	}
}

// A failure after a success moves lastPolledAt and keeps lastSuccessAt, so a
// failing target still says when it last answered (seed#2523).
func TestUpdateLastPollFailureKeepsLastSuccess(t *testing.T) {
	db, target := lastPollTarget(t)
	ctx := context.Background()

	if err := db.PollingTargets().
		UpdateLastPoll(ctx, target.ClientID, target.ID, "error", "request timeout"); err != nil {
		t.Fatalf("UpdateLastPoll(error): %v", err)
	}
	never, err := db.PollingTargets().Get(ctx, database.DefaultClientID, target.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if !never.LastSuccessAt.IsZero() {
		t.Errorf("lastSuccessAt = %v before any success, want zero", never.LastSuccessAt)
	}

	if updErr := db.PollingTargets().UpdateLastPoll(ctx, target.ClientID, target.ID, "ok", ""); updErr != nil {
		t.Fatalf("UpdateLastPoll(ok): %v", updErr)
	}
	ok, err := db.PollingTargets().Get(ctx, database.DefaultClientID, target.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	// Windows' clock can stand still between two polls this close together.
	for !time.Now().After(ok.LastPolledAt) {
		time.Sleep(time.Millisecond)
	}
	if updErr := db.PollingTargets().
		UpdateLastPoll(ctx, target.ClientID, target.ID, "error", "request timeout"); updErr != nil {
		t.Fatalf("UpdateLastPoll(error): %v", updErr)
	}
	failed, err := db.PollingTargets().Get(ctx, database.DefaultClientID, target.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}

	if !failed.LastSuccessAt.Equal(ok.LastSuccessAt) {
		t.Errorf("lastSuccessAt = %v after a failure, want the earlier success %v",
			failed.LastSuccessAt, ok.LastSuccessAt)
	}
	if !failed.LastPolledAt.After(ok.LastPolledAt) {
		t.Errorf("lastPolledAt = %v, want later than the success at %v", failed.LastPolledAt, ok.LastPolledAt)
	}
}

// TestUpdateLastPollRecordsAFailureAndThenClearsIt covers the operator-visible
// sequence: a target that failed and then answered must not keep showing the
// old reason next to an "ok" status.
func TestUpdateLastPollRecordsAFailureAndThenClearsIt(t *testing.T) {
	db, target := lastPollTarget(t)
	ctx := context.Background()

	if err := db.PollingTargets().UpdateLastPoll(
		ctx, target.ClientID, target.ID, "error", "no configured credential succeeded",
	); err != nil {
		t.Fatalf("UpdateLastPoll(error): %v", err)
	}

	got, err := db.PollingTargets().Get(ctx, database.DefaultClientID, target.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.LastStatus != "error" || got.LastError == "" {
		t.Errorf("lastStatus = %q, lastError = %q, want error + a reason",
			got.LastStatus, got.LastError)
	}

	if updErr := db.PollingTargets().UpdateLastPoll(ctx, target.ClientID, target.ID, "ok", ""); updErr != nil {
		t.Fatalf("UpdateLastPoll(ok): %v", updErr)
	}

	got, err = db.PollingTargets().Get(ctx, database.DefaultClientID, target.ID)
	if err != nil {
		t.Fatalf("Get after recovery: %v", err)
	}
	if got.LastStatus != "ok" {
		t.Errorf("lastStatus = %q, want ok", got.LastStatus)
	}
	if got.LastError != "" {
		t.Errorf("lastError = %q, want the stale reason cleared", got.LastError)
	}
}

// A partial poll reached the device, so it stamps lastSuccessAt like a
// success, and keeps its error for the operator (#4154).
func TestUpdateLastPollPartialIsASuccess(t *testing.T) {
	db, target := lastPollTarget(t)
	ctx := context.Background()

	if err := db.PollingTargets().
		UpdateLastPoll(ctx, target.ClientID, target.ID, polling.StatusPartial, "lldp: timeout"); err != nil {
		t.Fatalf("UpdateLastPoll(partial): %v", err)
	}
	got, err := db.PollingTargets().Get(ctx, database.DefaultClientID, target.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.LastStatus != polling.StatusPartial || got.LastError != "lldp: timeout" {
		t.Errorf("outcome = (%q, %q), want (partial, lldp: timeout)", got.LastStatus, got.LastError)
	}
	if !got.LastSuccessAt.Equal(got.LastPolledAt) {
		t.Errorf("lastSuccessAt = %v, want the poll's time %v", got.LastSuccessAt, got.LastPolledAt)
	}
}

// A poll outcome is stored only for a target of the client that polled it.
func TestUpdateLastPollLeavesAnotherClientsTarget(t *testing.T) {
	t.Parallel()
	db, theirs := twoTenantDB(t)
	repo := db.PollingTargets()

	require.NoError(t, repo.UpdateLastPoll(t.Context(), clientA, theirs.ID, "error", "timeout"))
	got, err := repo.Get(t.Context(), clientB, theirs.ID)
	require.NoError(t, err)
	require.Empty(t, got.LastStatus)
	require.Error(t, repo.UpdateLastPoll(t.Context(), "", theirs.ID, "error", "timeout"))

	require.NoError(t, repo.UpdateLastPoll(t.Context(), clientB, theirs.ID, "ok", ""))
	got, err = repo.Get(t.Context(), clientB, theirs.ID)
	require.NoError(t, err)
	require.Equal(t, "ok", got.LastStatus)
}
