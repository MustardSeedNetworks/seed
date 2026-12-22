package iftable_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/polling/snmp"
	snmpanomaly "github.com/MustardSeedNetworks/seed/internal/polling/snmp/anomaly"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/collectors/iftable"
	"github.com/MustardSeedNetworks/seed/internal/timeseries/ifrate"
)

// faultingAgent is one up Ethernet port taking fcsPerSecond FCS errors, each
// also counted in ifInErrors (RFC 3635 §3.2.7), as NIAC's fcs_errors fault
// does. Every request costs the agent step of its clock, so the walks read the
// counters at different moments, and the counters are worth what the clock
// says when the request lands.
type faultingAgent struct {
	clock time.Duration
	step  time.Duration
}

const fcsPerSecond = 12

func (a *faultingAgent) errors() uint32 { return uint32(a.clock.Seconds() * fcsPerSecond) }

func (a *faultingAgent) Get(_ context.Context, oids []string) ([]snmp.Varbind, error) {
	a.clock += a.step
	out := make([]snmp.Varbind, len(oids))
	for i, oid := range oids {
		out[i].OID = oid
		switch oid {
		case "1.3.6.1.2.1.1.3.0":
			out[i].Value = uint32(a.clock / (10 * time.Millisecond))
		case "1.3.6.1.2.1.2.2.1.14.1", "1.3.6.1.2.1.10.7.2.1.3.1":
			out[i].Value = a.errors()
		}
	}
	return out, nil
}

func (a *faultingAgent) Walk(_ context.Context, prefix string) ([]snmp.Varbind, error) {
	a.clock += a.step
	switch {
	case strings.HasPrefix(prefix, "1.3.6.1.2.1.2.2.1"):
		return []snmp.Varbind{
			{OID: "1.3.6.1.2.1.2.2.1.2.1", Value: "Hu1/0/49"},
			{OID: "1.3.6.1.2.1.2.2.1.3.1", Value: uint32(6)},
			{OID: "1.3.6.1.2.1.2.2.1.8.1", Value: 1},
			{OID: "1.3.6.1.2.1.2.2.1.14.1", Value: a.errors()},
		}, nil
	case strings.HasPrefix(prefix, "1.3.6.1.2.1.10.7.2.1"):
		return []snmp.Varbind{{OID: "1.3.6.1.2.1.10.7.2.1.3.1", Value: a.errors()}}, nil
	}
	return nil, nil
}

func (*faultingAgent) WalkLimit(context.Context, string, int) ([]snmp.Varbind, error) {
	return nil, nil
}

// A port whose only errors are FCS errors raises the FCS finding and nothing
// else, however long the walks take. The walks read ifInErrors and
// dot3StatsFCSErrors apart; when the gap between them shrinks from one poll
// to the next (a loaded agent that recovers), the ifInErrors delta outgrows
// the FCS delta, and over a short interval the difference used to read as
// receive errors that are not FCS (snmp-interface-errors on the
// manufacturing pack's Hu1/0/49, in the poll right after the PoE fault poll).
func TestFCSErrorsAreNotReadAsInterfaceErrors(t *testing.T) {
	t.Parallel()

	agent := &faultingAgent{clock: time.Minute, step: time.Second}
	pub := &capturingPublisher{}
	collector := iftable.New(
		func(snmp.Target, snmp.ResolvedCredentials) (snmp.Client, error) { return agent, nil },
		pub,
		func() time.Time { return time.Unix(0, 0).Add(agent.clock).UTC() },
	)
	target := snmp.Target{ID: "PLT-ACC-SW01", ClientID: "c1"}
	collect := func() {
		t.Helper()
		if err := collector.Collect(t.Context(), target, snmp.ResolvedCredentials{}); err != nil {
			t.Fatalf("Collect: %v", err)
		}
	}

	collect()
	agent.clock += 15 * time.Second
	agent.step = 50 * time.Millisecond
	collect()

	rater := ifrate.NewRater()
	var rates []ifrate.Rate
	for _, obs := range pub.obs {
		rates = rater.Observe(obs.RateSnapshot())
	}
	if len(rates) != 1 {
		t.Fatalf("rated %d interfaces, want 1", len(rates))
	}
	var got []string
	for _, d := range snmpanomaly.NewDetector().IfTable(pub.obs[1], rates) {
		got = append(got, d.DefKey)
	}
	if len(got) != 1 || got[0] != snmpanomaly.DefFCSErrors {
		t.Errorf("findings = %v, want only %s", got, snmpanomaly.DefFCSErrors)
	}
}
