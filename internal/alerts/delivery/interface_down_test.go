package delivery_test

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/anomaly"
	"github.com/MustardSeedNetworks/seed/internal/anomaly/alertbridge"
	"github.com/MustardSeedNetworks/seed/internal/polling/observation"
	snmpanomaly "github.com/MustardSeedNetworks/seed/internal/polling/snmp/anomaly"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/collectors/iftable"
)

// Interface down is the SNMP anomaly snmp-interface-down, raised through the
// anomaly bridge. raiseInterfaceDown drives the production path, producer to
// Coordinator to bridge to writer, with a port on target read up and then
// down at at. Only the anomaly store is a fake.
func raiseInterfaceDown(t *testing.T, writer alertbridge.Writer, target string, at time.Time) {
	t.Helper()
	ctx := context.Background()
	logger := slog.New(slog.DiscardHandler)
	cat, err := anomaly.NewCatalog(snmpanomaly.Defs()...)
	if err != nil {
		t.Fatal(err)
	}
	coord := anomaly.NewCoordinator(anomaly.NewEngine(cat), nopAnomalyStore{})
	bridge, err := alertbridge.New(writer, nopAlertResolver{}, logger)
	if err != nil {
		t.Fatal(err)
	}
	if err = bridge.Start(ctx); err != nil {
		t.Fatal(err)
	}
	coord.SetAlertSink(bridge)
	producer, err := snmpanomaly.New(coord, noHistory{}, logger)
	if err != nil {
		t.Fatal(err)
	}
	if err = producer.Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = producer.Stop(context.Background()) })

	port := func(oper int, observed time.Time) iftable.Observation {
		return iftable.Observation{TargetID: target, ObservedAt: observed, Rows: []iftable.Row{
			{IfIndex: 5, IfName: "eth0", IfAdmin: 1, IfOper: oper},
		}}
	}
	const ifUp, ifDown = 1, 2
	producer.ObserveIfTable(ctx, port(ifUp, at.Add(-time.Minute)), nil)
	producer.ObserveIfTable(ctx, port(ifDown, at), nil)
}

type nopAnomalyStore struct{}

func (nopAnomalyStore) Upsert(context.Context, []anomaly.Record) error          { return nil }
func (nopAnomalyStore) MarkResolved(context.Context, []string, time.Time) error { return nil }
func (nopAnomalyStore) LoadActive(context.Context) ([]anomaly.Record, error)    { return nil, nil }

type nopAlertResolver struct{}

func (nopAlertResolver) ResolveAnomalies(context.Context, []string, time.Time) (int64, error) {
	return 0, nil
}

func (nopAlertResolver) EscalateAnomaly(context.Context, string, string, []string, time.Time) (bool, error) {
	return false, nil
}

type noHistory struct{}

func (noHistory) LatestPerTarget(context.Context, string) ([]*observation.SNMPObservation, error) {
	return nil, nil
}
