package dhcp_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/anomaly"
	"github.com/MustardSeedNetworks/seed/internal/dhcp"
	dhcpanomaly "github.com/MustardSeedNetworks/seed/internal/dhcp/anomaly"
)

// rogueEvents keeps what the detector told its listener, by server IP.
type rogueEvents struct {
	detected, resolved []string
	shared             []dhcp.SharedAddress
}

func (e *rogueEvents) OnRogueDetected(s dhcp.RogueServer) { e.detected = append(e.detected, s.IP) }
func (e *rogueEvents) OnRogueResolved(s dhcp.RogueServer) { e.resolved = append(e.resolved, s.IP) }

func (e *rogueEvents) OnSharedAddresses(shared []dhcp.SharedAddress) { e.shared = shared }

func (e *rogueEvents) want(t *testing.T, step string, detected, resolved int) {
	t.Helper()
	if len(e.detected) != detected || len(e.resolved) != resolved {
		t.Fatalf("%s: detected %v resolved %v, want %d and %d", step, e.detected, e.resolved, detected, resolved)
	}
}

func newListenedDetector(alert bool) (*dhcp.RogueDetector, *rogueEvents) {
	rd := dhcp.NewRogueDetector(&dhcp.RogueDetectorConfig{
		Interface: "eth0", KnownServers: dhcp.KnownAddresses("10.0.0.2"), AlertOnDetection: alert,
	}, dhcp.WithQuietWindow(time.Minute))
	events := &rogueEvents{}
	rd.SetListener(events)
	return rd, events
}

// An unauthorized server is reported once however often it offers, and
// resolved once it has been quiet for the window; an authorized one never.
func TestRogueReportedOnceAndResolvedAfterQuietWindow(t *testing.T) {
	t.Parallel()
	rd, events := newListenedDetector(true)
	rd.RecordDetectedServer("10.0.0.2", "02:00:00:00:00:02")
	events.want(t, "authorized offer", 0, 0)
	rd.RecordDetectedServer("10.0.0.3", "02:00:00:00:00:03")
	rd.RecordDetectedServer("10.0.0.3", "02:00:00:00:00:03")
	events.want(t, "rogue offers", 1, 0)
	if events.detected[0] != "10.0.0.3" {
		t.Fatalf("detected %v, want 10.0.0.3", events.detected)
	}

	rd.RogueReconcile(time.Now().Add(30 * time.Second))
	events.want(t, "inside the window", 1, 0)
	rd.RogueReconcile(time.Now().Add(2 * time.Minute))
	events.want(t, "past the window", 1, 1)

	rd.RecordDetectedServer("10.0.0.3", "02:00:00:00:00:03")
	events.want(t, "offering again", 2, 1)
}

// Authorizing a reported rogue resolves it; removing it from the list again
// reports it while it is still offering.
func TestRogueFollowsTheKnownServerList(t *testing.T) {
	t.Parallel()
	rd, events := newListenedDetector(true)
	rd.RecordDetectedServer("10.0.0.3", "02:00:00:00:00:03")
	rd.UpdateKnownServers(dhcp.KnownAddresses("10.0.0.2", "10.0.0.3"))
	events.want(t, "authorized", 1, 1)
	rd.UpdateKnownServers(dhcp.KnownAddresses("10.0.0.2"))
	events.want(t, "deauthorized", 2, 1)
}

// With alerting off nothing is reported; turning it on reports a rogue still
// offering, and turning it off resolves it.
func TestRogueFollowsAlertOnDetection(t *testing.T) {
	t.Parallel()
	rd, events := newListenedDetector(false)
	rd.RecordDetectedServer("10.0.0.3", "02:00:00:00:00:03")
	events.want(t, "alerting off", 0, 0)
	rd.SetAlertOnDetection(true)
	events.want(t, "alerting on", 1, 0)
	if !rd.GetConfig().AlertOnDetection {
		t.Fatal("the live config does not show alerting on")
	}
	rd.SetAlertOnDetection(false)
	events.want(t, "alerting off again", 1, 1)
}

// An offer whose server identifier is the address it was sent from
// corroborates the server; a server known only from an identifier does not.
func TestRogueServerCorroboration(t *testing.T) {
	t.Parallel()
	rd := detectorWithKnown(authorizedIP)
	rd.RogueProcessPacket(decode(t, offerRogue))
	rd.RecordDetectedServer("192.0.2.200", "02:00:00:00:00:c8")
	corroborated := map[string]bool{}
	for _, s := range rd.GetRogueServers() {
		corroborated[s.IP] = s.Corroborated
	}
	if !corroborated[rogueIP] || corroborated["192.0.2.200"] {
		t.Fatalf("corroborated = %v, want only %s", corroborated, rogueIP)
	}
}

// A rogue reported before a restart stays reported without a second report
// while it offers, and is resolved once it has been quiet for the window.
func TestRestoredRogueResolvesAfterTheQuietWindow(t *testing.T) {
	t.Parallel()
	rd, events := newListenedDetector(true)
	rd.Restore([]dhcp.RogueServer{{IP: "10.0.0.3", MAC: "02:00:00:00:00:03"}, {IP: "10.0.0.4"}}, nil)
	rd.RogueReconcile(time.Now().Add(30 * time.Second))
	events.want(t, "inside the window", 0, 0)
	rd.RecordDetectedServer("10.0.0.3", "02:00:00:00:00:03")
	events.want(t, "offering after the restart", 0, 0)
	rd.RogueReconcile(time.Now().Add(2 * time.Minute))
	events.want(t, "past the window", 0, 2)
}

// A restored rogue that has been authorized since is resolved at once, as is
// every one when alerting is off.
func TestRestoredRogueNoLongerAlertingResolvesAtOnce(t *testing.T) {
	t.Parallel()
	rd, events := newListenedDetector(true)
	rd.Restore([]dhcp.RogueServer{{IP: "10.0.0.2"}, {IP: "10.0.0.3"}}, nil) // .2 is on the known list
	events.want(t, "authorized", 0, 1)

	rd, events = newListenedDetector(false)
	rd.Restore([]dhcp.RogueServer{{IP: "10.0.0.3"}}, nil)
	events.want(t, "alerting off", 0, 1)
}

const (
	realMAC  = "02:00:00:00:00:02"
	otherMAC = "02:00:00:00:00:66"
)

// Two devices offering as a server listed by its address alone are a shared
// address, not a rogue, until the list names the hardware address of one.
func TestSecondDeviceBehindAKnownAddress(t *testing.T) {
	t.Parallel()
	rd, events := newListenedDetector(true)
	rd.RecordDetectedServer("10.0.0.2", realMAC)
	rd.RecordDetectedServer("10.0.0.2", realMAC)
	if len(events.shared) != 0 {
		t.Fatalf("one device is reported as shared: %v", events.shared)
	}
	rd.RecordDetectedServer("10.0.0.2", otherMAC)
	if len(events.shared) != 1 || !slices.Equal(events.shared[0].MACs, []string{realMAC, otherMAC}) {
		t.Fatalf("shared = %v, want both devices", events.shared)
	}
	events.want(t, "listed by address", 0, 0)
	for _, server := range rd.GetDetectedServers() {
		if !server.IsAuthorized || !server.Shared {
			t.Errorf("%+v, want authorized and shared", server)
		}
	}

	rd.UpdateKnownServers([]dhcp.KnownServer{{Address: "10.0.0.2", HardwareAddresses: []string{realMAC}}})
	if len(events.shared) != 0 {
		t.Errorf("still shared after the list names the device: %v", events.shared)
	}
	events.want(t, "the other device", 1, 0)
	rogues := rd.GetRogueServers()
	if len(rogues) != 1 || rogues[0].MAC != otherMAC || !rogues[0].KnownAddress || rogues[0].Shared {
		t.Errorf("rogues = %+v, want the other device", rogues)
	}

	rd.UpdateKnownServers([]dhcp.KnownServer{
		{Address: "10.0.0.2", HardwareAddresses: []string{"02-00-00-00-00-02", "02-00-00-00-00-66"}},
	})
	events.want(t, "both listed", 1, 1)
}

func TestSharedAddressEndsAfterTheQuietWindow(t *testing.T) {
	t.Parallel()
	rd, events := newListenedDetector(true)
	rd.Restore(nil, []dhcp.SharedAddress{{IP: "10.0.0.2", MACs: []string{realMAC, otherMAC}}})
	rd.RogueReconcile(time.Now().Add(30 * time.Second))
	rd.RecordDetectedServer("10.0.0.2", realMAC)
	rd.RecordDetectedServer("10.0.0.2", otherMAC)
	if len(events.shared) != 0 {
		t.Fatalf("the address known before the restart is reported again: %v", events.shared)
	}
	rd.SetAlertOnDetection(false)
	rd.SetAlertOnDetection(true)
	if len(events.shared) != 1 {
		t.Fatalf("shared = %v after alerting is on again", events.shared)
	}
	rd.RogueReconcile(time.Now().Add(2 * time.Minute))
	if len(events.shared) != 0 {
		t.Errorf("still shared past the window: %v", events.shared)
	}
}

// A sender chooses its hardware address, so made-up ones neither fill the memory
// nor hide another device: a place is free again once its device is quiet.
func TestMadeUpHardwareAddressesAreBounded(t *testing.T) {
	t.Parallel()
	rd := dhcp.NewRogueDetector(&dhcp.RogueDetectorConfig{
		Interface: "eth0", AlertOnDetection: true,
		KnownServers: []dhcp.KnownServer{{Address: "10.0.0.2", HardwareAddresses: []string{realMAC}}},
	}, dhcp.WithQuietWindow(time.Minute))
	now := time.Now()
	for i := range 100 {
		rd.AddNewServer("10.0.0.2", fmt.Sprintf("02:00:00:00:01:%02x", i), now)
	}
	if n := rd.DetectedServersCount(); n != dhcp.MaxServerDevices {
		t.Fatalf("%d devices kept, want %d", n, dhcp.MaxServerDevices)
	}
	rd.AddNewServer("10.0.0.2", realMAC, now)
	if n := rd.DetectedServersCount(); n != dhcp.MaxServerDevices+1 {
		t.Errorf("the listed device was not kept: %d devices", n)
	}
	rd.AddNewServer("10.0.0.2", otherMAC, now.Add(2*time.Minute))
	if !slices.ContainsFunc(rd.GetRogueServers(), func(s *dhcp.RogueServer) bool { return s.MAC == otherMAC }) {
		t.Error("a device is hidden by ones that are quiet")
	}
}

type noStore struct{}

func (noStore) Upsert(context.Context, []anomaly.Record) error          { return nil }
func (noStore) MarkResolved(context.Context, []string, time.Time) error { return nil }
func (noStore) LoadActive(context.Context) ([]anomaly.Record, error)    { return nil, nil }

// What was found on one interface ends when the detector leaves it, and does not
// mix with the same address on the next one, which is another network's server.
func TestInterfaceChangeEndsWhatWasFound(t *testing.T) {
	t.Parallel()
	catalog, err := anomaly.NewCatalog(dhcpanomaly.Defs()...)
	if err != nil {
		t.Fatal(err)
	}
	coord := anomaly.NewCoordinator(anomaly.NewEngine(catalog), noStore{})
	rd, _ := newListenedDetector(true)
	producer, err := dhcpanomaly.New(coord, func() string { return rd.GetConfig().Interface }, nil)
	if err != nil {
		t.Fatal(err)
	}
	rd.SetListener(producer)
	want := func(step string, def string, ifaces ...string) {
		t.Helper()
		var got []string
		for _, open := range coord.OpenOf(def) {
			got = append(got, open.Subject.ID)
		}
		if !slices.Equal(got, ifaces) {
			t.Errorf("%s: %s is open on %v, want %v", step, def, got, ifaces)
		}
	}
	move := func(iface string) {
		t.Helper()
		if moveErr := rd.SetInterface(iface); moveErr != nil {
			t.Fatal(moveErr)
		}
	}

	rd.RecordDetectedServer("10.0.0.2", realMAC)
	rd.RecordDetectedServer("10.0.0.2", otherMAC)
	rd.RecordDetectedServer("10.0.0.3", otherMAC)
	move("eth0")
	want("the same interface", dhcpanomaly.DefSharedAddress, "eth0")
	want("the same interface", dhcpanomaly.DefRogueServer, "eth0")

	move("eth1")
	want("after the change", dhcpanomaly.DefSharedAddress)
	want("after the change", dhcpanomaly.DefRogueServer)
	rd.RecordDetectedServer("10.0.0.2", "02:00:00:00:00:77")
	want("one device on the new interface", dhcpanomaly.DefSharedAddress)
	rd.RecordDetectedServer("10.0.0.2", "02:00:00:00:00:88")
	want("two devices on the new interface", dhcpanomaly.DefSharedAddress, "eth1")
	finding := coord.OpenOf(dhcpanomaly.DefSharedAddress)[0].Evidence[anomaly.EvidenceFinding]
	if strings.Contains(finding, otherMAC) {
		t.Errorf("a device of the old interface is in the new finding: %s", finding)
	}
}
