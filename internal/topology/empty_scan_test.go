package topology_test

import (
	"context"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/polling/observation"
	"github.com/MustardSeedNetworks/seed/internal/topology"
)

// A pass over a kind no device reports used to leave its mark at zero, so every
// later pass walked the whole retention window again (seed#4371).
func TestReconcileOnce_AnEmptyScanAdvancesTheMark(t *testing.T) {
	t.Parallel()
	type reconciler interface {
		ReconcileOnce(ctx context.Context) error
	}
	settings := newFakeSettings()
	obs := &fakeObservations{}
	sysInfo, err := topology.NewSysInfoReconciler(topology.Config{
		Observations: obs, Nodes: &fakeNodes{}, Settings: settings, Logger: silentLogger(), Now: at,
	})
	if err != nil {
		t.Fatal(err)
	}
	ifTable, err := topology.NewIfTableReconciler(topology.IfTableConfig{
		Observations: obs, Store: newFakeIfStore(), Settings: settings, Logger: silentLogger(), Now: at,
	})
	if err != nil {
		t.Fatal(err)
	}
	arp, err := topology.NewARPReconciler(topology.ARPConfig{
		Observations: obs, Store: newFakeARPStore(), Settings: settings, Logger: silentLogger(), Now: at,
	})
	if err != nil {
		t.Fatal(err)
	}
	edge, err := topology.NewEdgeReconciler(topology.EdgeConfig{
		Observations: obs, Store: newFakeEdgeStore(), Settings: settings, Logger: silentLogger(), Now: at,
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range []reconciler{sysInfo, ifTable, arp, edge} {
		if err = r.ReconcileOnce(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	want := observation.AfterEmptyScan(time.Time{}, at()).Format(time.RFC3339Nano)
	for _, key := range []string{
		"topology.sysinfo.high_water", "topology.iftable.high_water", "topology.arp.high_water",
		"topology.edge.high_water", "topology.edge.fdb.high_water",
	} {
		if got, _ := settings.GetWithDefault(t.Context(), key, ""); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
}
