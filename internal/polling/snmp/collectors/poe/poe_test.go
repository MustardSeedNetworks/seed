package poe_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/polling/snmp"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/collectors/poe"
)

const portTable = "1.3.6.1.2.1.105.1.1.1"

type fakeClient struct {
	rows    []snmp.Varbind
	walkErr error
	walked  []string
}

func (*fakeClient) Get(context.Context, []string) ([]snmp.Varbind, error) {
	return nil, errors.New("Get not used by poe")
}

func (f *fakeClient) Walk(_ context.Context, prefix string) ([]snmp.Varbind, error) {
	f.walked = append(f.walked, prefix)
	if f.walkErr != nil {
		return nil, f.walkErr
	}
	return f.rows, nil
}

func (*fakeClient) WalkLimit(context.Context, string, int) ([]snmp.Varbind, error) {
	return nil, errors.New("WalkLimit not used by poe")
}

type fakePublisher struct {
	got []poe.Observation
	err error
}

func (p *fakePublisher) PublishPoE(_ context.Context, obs poe.Observation) error {
	if p.err != nil {
		return p.err
	}
	p.got = append(p.got, obs)
	return nil
}

func factoryFor(c *fakeClient) snmp.ClientFactory {
	return func(snmp.Target, snmp.ResolvedCredentials) (snmp.Client, error) { return c, nil }
}

func at() time.Time { return time.Date(2026, 12, 9, 8, 0, 0, 0, time.UTC) }

func cell(col, index string, value any) snmp.Varbind {
	return snmp.Varbind{OID: "." + portTable + "." + col + "." + index, Value: value}
}

func collect(t *testing.T, fc *fakeClient) poe.Observation {
	t.Helper()
	pub := &fakePublisher{}
	if err := poe.New(factoryFor(fc), pub, at).Collect(
		context.Background(), snmp.Target{ID: "sw-1", ClientID: "default"}, snmp.ResolvedCredentials{},
	); err != nil {
		t.Fatalf("Collect: %v", err)
	}
	if len(pub.got) != 1 {
		t.Fatalf("published %d observations, want 1", len(pub.got))
	}
	return pub.got[0]
}

// A two-member stack: group 2 port 1 delivers class-4 power, group 1 port 3
// has nothing attached and group 1 port 1 reports a fault with power still
// enabled. Rows come back ordered by group, then port, whatever the walk order.
func TestCollect_PortsAcrossGroups(t *testing.T) {
	t.Parallel()
	fc := &fakeClient{rows: []snmp.Varbind{
		cell("3", "1.1", 1), cell("3", "1.3", 1), cell("3", "2.1", 1),
		cell("6", "1.1", poe.DetectionFault), cell("6", "1.3", poe.DetectionSearching),
		cell("6", "2.1", poe.DetectionDeliveringPower),
		cell("7", "1.1", 3), cell("7", "1.3", 3), cell("7", "2.1", 2),
		cell("10", "1.1", 1), cell("10", "1.3", 1), cell("10", "2.1", 5),
		cell("8", "2.1", uint(4)), // pethPsePortMPSAbsentCounter, not read
	}}
	obs := collect(t, fc)
	if obs.TargetID != "sw-1" || obs.ClientID != "default" || !obs.ObservedAt.Equal(at()) {
		t.Errorf("identity = %q/%q at %v", obs.ClientID, obs.TargetID, obs.ObservedAt)
	}
	want := []poe.Port{
		{Group: 1, Port: 1, AdminEnabled: true, DetectionStatus: poe.DetectionFault, Priority: 3, Class: 1},
		{Group: 1, Port: 3, AdminEnabled: true, DetectionStatus: poe.DetectionSearching, Priority: 3, Class: 1},
		{Group: 2, Port: 1, AdminEnabled: true, DetectionStatus: poe.DetectionDeliveringPower, Priority: 2, Class: 5},
	}
	if !slices.Equal(obs.Ports, want) {
		t.Errorf("ports = %+v\nwant    %+v", obs.Ports, want)
	}
	if !slices.Equal(fc.walked, []string{portTable}) {
		t.Errorf("walked %v, want only pethPsePortTable", fc.walked)
	}
}

func TestCollect_AdminDisabledPort(t *testing.T) {
	t.Parallel()
	obs := collect(t, &fakeClient{rows: []snmp.Varbind{
		cell("3", "1.7", 2), cell("6", "1.7", poe.DetectionDisabled),
	}})
	want := []poe.Port{{Group: 1, Port: 7, DetectionStatus: poe.DetectionDisabled}}
	if !slices.Equal(obs.Ports, want) {
		t.Errorf("ports = %+v, want %+v", obs.Ports, want)
	}
}

// A switch that sources no power answers the walk with nothing; that is an
// empty observation, not an error.
func TestCollect_NoPSETable(t *testing.T) {
	t.Parallel()
	if obs := collect(t, &fakeClient{}); len(obs.Ports) != 0 {
		t.Errorf("ports = %+v, want none", obs.Ports)
	}
}

func TestCollect_IgnoresMalformedIndexes(t *testing.T) {
	t.Parallel()
	obs := collect(t, &fakeClient{rows: []snmp.Varbind{
		cell("6", "1", poe.DetectionDeliveringPower),
		cell("6", "1.2.3", poe.DetectionDeliveringPower),
		cell("6", "x.2", poe.DetectionDeliveringPower),
		{OID: ".1.3.6.1.2.1.105.1.3.1.1.4.1", Value: uint(120)}, // pethMainPseConsumptionPower
		cell("6", "1.2", "not an integer"),
	}})
	want := []poe.Port{{Group: 1, Port: 2}}
	if !slices.Equal(obs.Ports, want) {
		t.Errorf("ports = %+v, want %+v", obs.Ports, want)
	}
}

func TestCollect_Errors(t *testing.T) {
	t.Parallel()
	target := snmp.Target{ID: "sw-1"}
	boom := errors.New("boom")
	tests := []struct {
		name string
		c    *poe.Collector
	}{
		{"no factory", poe.New(nil, &fakePublisher{}, at)},
		{"no publisher", poe.New(factoryFor(&fakeClient{}), nil, at)},
		{"dial", poe.New(func(snmp.Target, snmp.ResolvedCredentials) (snmp.Client, error) {
			return nil, boom
		}, &fakePublisher{}, at)},
		{"walk", poe.New(factoryFor(&fakeClient{walkErr: boom}), &fakePublisher{}, at)},
		{"publish", poe.New(factoryFor(&fakeClient{}), &fakePublisher{err: boom}, at)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if err := tt.c.Collect(context.Background(), target, snmp.ResolvedCredentials{}); err == nil {
				t.Error("Collect succeeded, want an error")
			}
		})
	}
}

func TestName(t *testing.T) {
	t.Parallel()
	if got := poe.New(nil, nil, nil).Name(); got != "poe" {
		t.Errorf("Name = %q, want poe", got)
	}
}
