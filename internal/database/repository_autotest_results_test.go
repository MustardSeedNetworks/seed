package database_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/diagnostics/autotest"
)

func autotestRecord(id string, started time.Time) *autotest.Report {
	return &autotest.Report{
		ID: id, Interface: "eth0", JackLabel: "B2-3F-R301-P07", AssetTag: "PP-0042",
		Verdict: autotest.OutcomeFail, StartedAt: started, DurationMs: 4210,
		Stages: []autotest.StageReport{
			{
				Stage: autotest.StageLink, Outcome: autotest.OutcomePass, Reason: autotest.ReasonOK,
				Readings: []autotest.Reading{{Label: "speed", Value: "1000 Mb/s"}}, DurationMs: 3,
			},
			{
				Stage: autotest.StageDHCP, Outcome: autotest.OutcomeFail, Reason: autotest.ReasonNoLeaseFound,
				Message: "no lease", DurationMs: 4000,
			},
		},
	}
}

// A stored record reads back exactly, newest first, and an id is stored once.
func TestAutotestResultsRoundTrip(t *testing.T) {
	db, cleanup := testDB(t)
	defer cleanup()
	ctx := t.Context()
	repo := db.AutotestResults()

	older := autotestRecord("0b6c3f0e-6a53-4c43-9a43-2f1d0f6b8a01",
		time.Date(2026, 10, 16, 9, 0, 0, 123456789, time.UTC))
	newer := autotestRecord("0b6c3f0e-6a53-4c43-9a43-2f1d0f6b8a02",
		time.Date(2026, 10, 16, 10, 0, 0, 0, time.UTC))
	require.NoError(t, repo.Insert(ctx, older))
	require.NoError(t, repo.Insert(ctx, newer))

	got, err := repo.Get(ctx, older.ID)
	require.NoError(t, err)
	require.Equal(t, older, got)

	list, err := repo.List(ctx)
	require.NoError(t, err)
	require.Len(t, list, 2)
	require.Equal(t, newer.ID, list[0].ID)

	require.ErrorIs(t, repo.Insert(ctx, older), autotest.ErrExists)
	_, err = repo.Get(ctx, "0b6c3f0e-6a53-4c43-9a43-2f1d0f6b8a03")
	require.ErrorIs(t, err, autotest.ErrNotFound)
}

// seed#4132: the re-test lookup finds the newest record of exactly the jack
// label and asset tag asked for, and a record keeps the run it re-tests.
func TestAutotestResultsLatestForLabel(t *testing.T) {
	db, cleanup := testDB(t)
	defer cleanup()
	ctx := t.Context()
	repo := db.AutotestResults()

	base := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
	older := autotestRecord("0b6c3f0e-6a53-4c43-9a43-2f1d0f6b8a11", base)
	newer := autotestRecord("0b6c3f0e-6a53-4c43-9a43-2f1d0f6b8a12", base.Add(time.Hour))
	newer.PreviousID = older.ID
	otherAsset := autotestRecord("0b6c3f0e-6a53-4c43-9a43-2f1d0f6b8a13", base.Add(2*time.Hour))
	otherAsset.AssetTag = "PP-0043"
	for _, r := range []*autotest.Report{older, newer, otherAsset} {
		require.NoError(t, repo.Insert(ctx, r))
	}

	tests := []struct {
		name, jack, asset string
		want              string
	}{
		{"newest of the label", "B2-3F-R301-P07", "PP-0042", newer.ID},
		{"asset tag is part of the label", "B2-3F-R301-P07", "PP-0043", otherAsset.ID},
		{"an unknown label has none", "B2-3F-R301-P08", "PP-0042", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := repo.LatestForLabel(ctx, tc.jack, tc.asset)
			if tc.want == "" {
				require.ErrorIs(t, err, autotest.ErrNotFound)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.want, got.ID)
		})
	}

	got, err := repo.Get(ctx, newer.ID)
	require.NoError(t, err)
	require.Equal(t, older.ID, got.PreviousID)
}
