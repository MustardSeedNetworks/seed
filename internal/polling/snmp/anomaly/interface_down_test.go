package snmpanomaly_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/alerts"
	"github.com/MustardSeedNetworks/seed/internal/anomaly"
	snmpanomaly "github.com/MustardSeedNetworks/seed/internal/polling/snmp/anomaly"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/collectors/iftable"
)

const (
	operUp             = 1
	operDown           = 2
	operNotPresent     = 6
	operLowerLayerDown = 7
	adminUp            = 1
	adminDown          = 2
)

func port(admin, oper int, alias string) iftable.Observation {
	return iftable.Observation{TargetID: target, Rows: []iftable.Row{
		{IfIndex: 3, IfName: "Gi0/3", IfAlias: alias, IfAdmin: admin, IfOper: oper},
	}}
}

// D-SEED-171: an admin-up port that is not up is down when Seed has seen it
// up, or when it is labelled; an unlabelled port never up is unused.
func TestInterfaceDownNeedsSeenUpOrALabel(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		polls []iftable.Observation
		want  int
	}{
		{"unlabelled, never up", []iftable.Observation{port(adminUp, operDown, "")}, 0},
		{"blank label, never up", []iftable.Observation{port(adminUp, operDown, "  ")}, 0},
		{"labelled, never up", []iftable.Observation{port(adminUp, operNotPresent, "uplink to core")}, 1},
		{"seen up, then down", []iftable.Observation{
			port(adminUp, operUp, ""), port(adminUp, operLowerLayerDown, ""),
		}, 1},
		{"seen up, then shut down", []iftable.Observation{
			port(adminUp, operUp, ""), port(adminDown, operDown, "uplink to core"),
		}, 0},
		{"labelled and up", []iftable.Observation{port(adminUp, operUp, "uplink to core")}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			d := snmpanomaly.NewDetector()
			var last []anomaly.Detection
			for _, obs := range tt.polls {
				last = d.IfTable(obs, nil)
			}
			require.Len(t, last, tt.want)
		})
	}
}

func TestInterfaceDownNamesTheRow(t *testing.T) {
	t.Parallel()
	d := snmpanomaly.NewDetector()
	dets := d.IfTable(port(adminUp, operLowerLayerDown, "uplink to core"), nil)
	require.Len(t, dets, 1)
	det := dets[0]
	require.Equal(t, snmpanomaly.DefInterfaceDown, det.DefKey)
	require.Equal(t, anomaly.SubjectRef{Kind: anomaly.SubjectInterface, ID: target + "/Gi0/3"}, det.Subject)
	require.Equal(t, "3", det.Evidence[alerts.EvidenceIfIndex])
	require.Equal(t, "Gi0/3", det.Evidence[alerts.EvidenceIfName])
	require.Equal(t, "7", det.Evidence[alerts.EvidenceIfOperStatus])
	require.Equal(t, "Gi0/3 (uplink to core): administratively up, operationally lowerLayerDown.",
		det.Evidence[snmpanomaly.EvidenceFinding])
}

// The hub's ruling: a 48-port access switch whose unused ports are admin up,
// unlabelled and empty raises nothing on its first poll.
func TestA48PortSwitchWithUnusedPortsRaisesNothingOnFirstPoll(t *testing.T) {
	t.Parallel()
	obs := iftable.Observation{TargetID: target}
	for i := 1; i <= 48; i++ {
		oper := operDown
		if i%2 == 0 {
			oper = operNotPresent
		}
		if i <= 4 {
			oper = operUp
		}
		obs.Rows = append(obs.Rows, iftable.Row{
			IfIndex: uint32(i), IfName: fmt.Sprintf("Gi1/0/%d", i), IfAdmin: adminUp, IfOper: oper,
		})
	}
	require.Empty(t, snmpanomaly.NewDetector().IfTable(obs, nil))
}

func TestMarkSeenUpExpectsThePortUp(t *testing.T) {
	t.Parallel()
	d := snmpanomaly.NewDetector()
	d.MarkSeenUp(target + "/Gi0/3")
	require.Equal(t, []string{snmpanomaly.DefInterfaceDown}, defs(d.IfTable(port(adminUp, operDown, ""), nil)))
}

func TestRecoveredIsUpOrShutDown(t *testing.T) {
	t.Parallel()
	obs := iftable.Observation{TargetID: target, Rows: []iftable.Row{
		{IfIndex: 1, IfName: "up", IfAdmin: adminUp, IfOper: operUp},
		{IfIndex: 2, IfName: "down", IfAdmin: adminUp, IfOper: operDown},
		{IfIndex: 3, IfName: "shut", IfAdmin: adminDown, IfOper: operDown},
	}}
	var got []string
	for _, s := range snmpanomaly.Recovered(obs) {
		got = append(got, s.ID)
	}
	require.Equal(t, []string{target + "/up", target + "/shut"}, got)
}
