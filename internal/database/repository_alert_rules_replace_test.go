package database_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/alerts"
)

func TestAlertRulesReplaceAll(t *testing.T) {
	t.Parallel()
	rule := func(name, group string) *alerts.Rule {
		return &alerts.Rule{
			Name: name, Enabled: true, AlertType: "system", AlertSeverity: "warning",
			AlertTitle: "t", GroupID: group,
		}
	}
	tests := []struct {
		name    string
		set     []*alerts.Rule
		wantErr string // empty: the set replaces the six built-ins
	}{
		{name: "replaces", set: []*alerts.Rule{rule("a", ""), rule("b", "")}},
		{name: "empty set", set: nil},
		{name: "bad last rule", set: []*alerts.Rule{rule("a", ""), {Name: "b"}}, wantErr: "(rule 2)"},
		{name: "duplicate names", set: []*alerts.Rule{rule("a", ""), rule("a", "")}, wantErr: `"a" is used twice`},
		// The group check fails inside the transaction, after a row went in.
		{
			name: "unknown group", set: []*alerts.Rule{rule("a", ""), rule("b", "grp-missing")},
			wantErr: "groupId does not name a device group",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			db, cleanup := testDB(t)
			defer cleanup()
			ctx := context.Background()
			repo := db.AlertRules()

			replaced, err := repo.ReplaceAll(ctx, tt.set)
			after, listErr := repo.List(ctx, false)
			require.NoError(t, listErr)
			if tt.wantErr != "" {
				require.ErrorContains(t, err, "alert_rules:")
				require.ErrorContains(t, err, tt.wantErr)
				require.Len(t, after, 6, "a refused set changes nothing")
				return
			}
			require.NoError(t, err)
			require.Equal(t, 6, replaced)
			require.Len(t, after, len(tt.set))
			for i, r := range after {
				require.Equal(t, tt.set[i].Name, r.Name)
				require.Equal(t, tt.set[i].ID, r.ID)
				require.Equal(t, 1, r.ThresholdCount)
			}
		})
	}
}
