package topology_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/polling/observation"
	"github.com/MustardSeedNetworks/seed/internal/topology"
)

// reconcileOne runs one sys_info observation with the given payload fields
// through the reconciler and returns the node store.
func reconcileOne(t *testing.T, fields map[string]any) *fakeNodes {
	t.Helper()
	fields["ClientID"] = "c"
	fields["TargetID"] = "t-1"
	fields["SysName"] = "dev-1"
	b, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	nodes := &fakeNodes{}
	r, err := topology.NewSysInfoReconciler(topology.Config{
		Observations: &fakeObservations{rows: []*observation.SNMPObservation{{
			ClientID: "c", TargetID: "t-1", Kind: "sys_info",
			ObservedAt: at(), PayloadJSON: string(b),
		}}},
		Nodes: nodes, Settings: newFakeSettings(), Logger: silentLogger(), Now: at,
	})
	if err != nil {
		t.Fatalf("reconciler: %v", err)
	}
	if err = r.ReconcileOnce(context.Background()); err != nil {
		t.Fatalf("ReconcileOnce: %v", err)
	}
	if len(nodes.upserts) != 1 {
		t.Fatalf("upserts = %d, want 1", len(nodes.upserts))
	}
	return nodes
}

// The vendor comes from the enterprise number, or from a maker sysDescr
// names when the number is unknown or is net-snmp's generic Linux agent
// (#4153).
func TestVendor(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, oid, descr, want string
	}{
		{"cisco", "1.3.6.1.4.1.9.1.2494", "Cisco IOS Software", "cisco"},
		{
			"ruckus icx under foundry's number", "1.3.6.1.4.1.1991.1.3.62.2.4",
			"Ruckus Wireless, Inc. ICX7150-24-POE, IronWare Version 10.0.10g", "ruckus",
		},
		{"ubiquiti by number", "1.3.6.1.4.1.41112.1.6", "EdgeSwitch 24", "ubiquiti"},
		{"aruba under hpe's number", "1.3.6.1.4.1.47196.4.1.1.1.211", "Aruba JL659A 6300M", "aruba"},
		{"fortinet", "1.3.6.1.4.1.12356.101.1.90", "", "fortinet"},
		{
			"unifi on net-snmp's linux agent", "1.3.6.1.4.1.8072.3.2.10",
			"Ubiquiti UniFi UDM-Pro 6.0.19 Linux 4.19.152 al324", "ubiquiti",
		},
		{"plain linux", "1.3.6.1.4.1.8072.3.2.10", "Linux pump-01 6.5.0", "linux"},
		{"net-snmp but not its linux agent", "1.3.6.1.4.1.8072.3.2.255", "", "unknown"},
		{"unknown number named in prose", "1.3.6.1.4.1.99999.1", "Ruckus SmartZone 100", "ruckus"},
		{"nothing known", "1.3.6.1.4.1.99999.1", "Some Vendor OS 1.0", "unknown"},
		{"enterprise 9 is not 99", "1.3.6.1.4.1.99.1", "", "unknown"},
		{"no oid, prose names it", "", "MikroTik RouterOS CRS326", "mikrotik"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			nodes := reconcileOne(t, map[string]any{"SysObjectID": tc.oid, "SysDescr": tc.descr})
			var meta map[string]string
			if err := json.Unmarshal([]byte(nodes.upserts[0].MetadataJSON), &meta); err != nil {
				t.Fatalf("metadata: %v", err)
			}
			if meta["vendor"] != tc.want {
				t.Errorf("vendor of (%q, %q) = %q, want %q", tc.oid, tc.descr, meta["vendor"], tc.want)
			}
		})
	}
}

// A polled node is reachable at the address seed polls it at, so that
// address fills its primary_ip (#4153); an observation without one fills
// nothing.
func TestReconcileOnce_FillsPrimaryIPFromTheTarget(t *testing.T) {
	t.Parallel()
	nodes := reconcileOne(t, map[string]any{"SysObjectID": "1.3.6.1.4.1.1991.1", "TargetIP": "192.0.2.5"})
	if got := nodes.filledIPs[nodes.upserts[0].ID]; got != "192.0.2.5" {
		t.Errorf("filled primary_ip = %q, want 192.0.2.5", got)
	}

	nodes = reconcileOne(t, map[string]any{"SysObjectID": "1.3.6.1.4.1.1991.1"})
	if len(nodes.filledIPs) != 0 {
		t.Errorf("filled %v without a target address", nodes.filledIPs)
	}
}
