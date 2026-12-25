package database_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/timeseries/scrape"
)

// TestReplaceProbesByKinds verifies the transactional replace-by-kind
// used by the health-check settings save (ADR-0027 P2): probes of the
// named kinds are swapped wholesale while probes of other kinds are
// left untouched.
func TestReplaceProbesByKinds(t *testing.T) {
	db, cleanup := testDB(t)
	defer cleanup()
	ctx := context.Background()
	repo := db.Probes()

	// Seed: two ping probes (health-check kind) and one dns probe (not a
	// health-check kind — must survive the replace).
	seed := []*database.Probe{
		{Kind: "ping", DisplayName: "a", Target: "a.example", IntervalSeconds: 60, Enabled: true},
		{Kind: "ping", DisplayName: "b", Target: "b.example", IntervalSeconds: 60, Enabled: false},
		{Kind: "dns", DisplayName: "dns1", Target: "example.com", IntervalSeconds: 60, Enabled: true},
	}
	for _, p := range seed {
		require.NoError(t, repo.CreateProbe(ctx, p))
	}

	// Replace all ping + tcp probes with a single new tcp probe.
	replacement := []*database.Probe{
		{Kind: "tcp", DisplayName: "c", Target: "c.example", IntervalSeconds: 30, Enabled: true},
	}
	err := repo.ReplaceProbesByKinds(ctx, database.DefaultClientID, []string{"ping", "tcp"}, replacement)
	require.NoError(t, err)

	all, err := repo.ListProbes(ctx, database.DefaultClientID, "")
	require.NoError(t, err)

	byKind := map[string]int{}
	for _, p := range all {
		byKind[p.Kind]++
		require.NotEmpty(t, p.ID, "replaced probe should have an id assigned")
		require.Equal(t, database.DefaultClientID, p.ClientID)
	}
	require.Equal(t, 0, byKind["ping"], "old ping probes should be deleted")
	require.Equal(t, 1, byKind["tcp"], "new tcp probe should be inserted")
	require.Equal(t, 1, byKind["dns"], "dns probe of a non-replaced kind must survive")
}

// TestReplaceProbesByKindsClearsToEmpty verifies that passing no
// replacement probes deletes all probes of the named kinds.
func TestReplaceProbesByKindsClearsToEmpty(t *testing.T) {
	db, cleanup := testDB(t)
	defer cleanup()
	ctx := context.Background()
	repo := db.Probes()

	require.NoError(t, repo.CreateProbe(ctx, &database.Probe{
		Kind: "ping", DisplayName: "a", Target: "a.example", IntervalSeconds: 60, Enabled: true,
	}))

	require.NoError(t, repo.ReplaceProbesByKinds(ctx, database.DefaultClientID, []string{"ping"}, nil))

	count, err := repo.CountProbes(ctx, database.DefaultClientID, "ping")
	require.NoError(t, err)
	require.Equal(t, 0, count)
}

// ProbeStatuses pairs each enabled probe of the client with its newest result;
// a probe that never ran comes back with a zero LastRun, and other clients'
// probes and disabled probes are left out.
func TestProbeStatuses(t *testing.T) {
	db, cleanup := testDB(t)
	defer cleanup()
	ctx := context.Background()
	repo := db.Probes()

	ran := &database.Probe{
		Kind:            "dns",
		DisplayName:     "Corp DNS",
		Target:          "a.example",
		IntervalSeconds: 60,
		Enabled:         true,
	}
	never := &database.Probe{
		Kind:            "ping",
		DisplayName:     "Never",
		Target:          "b.example",
		IntervalSeconds: 60,
		Enabled:         true,
	}
	off := &database.Probe{Kind: "ping", DisplayName: "Off", Target: "c.example", IntervalSeconds: 60, Enabled: false}
	for _, p := range []*database.Probe{ran, never, off} {
		require.NoError(t, repo.CreateProbe(ctx, p))
	}
	old := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	newest := old.Add(time.Minute)
	require.NoError(t, repo.RecordResult(ctx, &database.ProbeResult{
		ProbeID: ran.ID, ClientID: database.DefaultClientID, Kind: "dns", Timestamp: old, Success: false,
	}))
	require.NoError(t, repo.RecordResult(ctx, &database.ProbeResult{
		ProbeID:   ran.ID,
		ClientID:  database.DefaultClientID,
		Kind:      "dns",
		Timestamp: newest,
		Success:   true,
		LatencyMs: 7.5,
		Error:     "slow answer",
	}))

	got, err := repo.ProbeStatuses(ctx, database.DefaultClientID)
	require.NoError(t, err)
	require.Len(t, got, 2)
	byID := map[string]scrape.ProbeStatus{}
	for _, s := range got {
		byID[s.ProbeID] = s
	}
	require.Equal(t, scrape.ProbeStatus{
		ProbeID: ran.ID, Kind: "dns", Name: "Corp DNS", LastRun: newest, Success: true, LatencyMs: 7.5,
		Error: "slow answer",
	}, byID[ran.ID])
	require.True(t, byID[never.ID].LastRun.IsZero())
	require.NotContains(t, byID, off.ID)

	other, err := repo.ProbeStatuses(ctx, "another-client")
	require.NoError(t, err)
	require.Empty(t, other)
}

// Another client's probe is answered as one that does not exist, and stays.
func TestProbesByIDStayWithTheirClient(t *testing.T) {
	db, cleanup := testDB(t)
	defer cleanup()
	ctx := t.Context()
	repo := db.Probes()
	require.NoError(t, db.Clients().Create(ctx, &database.Client{ID: "other", Name: "Other", Slug: "other"}))
	theirs := &database.Probe{ClientID: "other", Kind: "ping", DisplayName: "theirs", Target: "t.example"}
	require.NoError(t, repo.CreateProbe(ctx, theirs))
	stored, err := repo.GetProbe(ctx, "other", theirs.ID)
	require.NoError(t, err)

	_, err = repo.GetProbe(ctx, database.DefaultClientID, theirs.ID)
	require.ErrorIs(t, err, database.ErrProbeNotFound)
	taken := *stored
	taken.ClientID, taken.DisplayName = database.DefaultClientID, "taken"
	require.ErrorIs(t, repo.UpdateProbe(ctx, &taken), database.ErrProbeNotFound)

	mine := &database.Probe{Kind: "ping", DisplayName: "mine", Target: "m.example"}
	require.NoError(t, repo.CreateProbe(ctx, mine))
	err = repo.ReplaceProbesByKinds(ctx, database.DefaultClientID, []string{"ping"}, []*database.Probe{&taken})
	require.ErrorIs(t, err, database.ErrProbeNotFound)
	_, err = repo.GetProbe(ctx, database.DefaultClientID, mine.ID)
	require.NoError(t, err, "a save that failed removed the stored probes")
	after, err := repo.GetProbe(ctx, "other", theirs.ID)
	require.NoError(t, err)
	require.Equal(t, stored, after)

	after.DisplayName = "renamed"
	require.NoError(t, repo.UpdateProbe(ctx, after))
	after.DisplayName = "saved"
	require.NoError(t, repo.ReplaceProbesByKinds(ctx, "other", []string{"ping"}, []*database.Probe{after}))
	after, err = repo.GetProbe(ctx, "other", theirs.ID)
	require.NoError(t, err)
	require.Equal(t, "saved", after.DisplayName)
}
