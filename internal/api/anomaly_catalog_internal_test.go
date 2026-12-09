package api

import (
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/anomaly"
)

// The catalog the shared engine runs on must meet the problem-catalog text
// bar (msn-docs-internal PROBLEM_CATALOG.md): a recommendation specific to its
// anomaly, never one equally true of another, and one that says how to confirm
// the fix so the follow-up closes itself.
func TestAnomalyCatalogMeetsTheTextBar(t *testing.T) {
	t.Parallel()

	defs := anomalyDefs()
	if _, err := anomaly.NewCatalog(defs...); err != nil {
		t.Fatalf("shipped catalog invalid: %v", err)
	}
	seen := make(map[string]string, len(defs))
	for _, d := range defs {
		if other, dup := seen[d.Recommendation]; dup {
			t.Errorf("%s and %s share a recommendation", other, d.ID)
		}
		seen[d.Recommendation] = d.ID
		if !strings.Contains(d.Recommendation, "Fixed when") && !strings.Contains(d.Recommendation, "Clears") {
			t.Errorf("%s: recommendation does not say how to confirm the fix", d.ID)
		}
	}
}
