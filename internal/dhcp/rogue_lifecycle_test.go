package dhcp_test

import (
	"testing"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/dhcp"
)

// rogueEvents keeps what the detector told its listener, by server IP.
type rogueEvents struct {
	detected, resolved []string
}

func (e *rogueEvents) OnRogueDetected(s dhcp.RogueServer) { e.detected = append(e.detected, s.IP) }
func (e *rogueEvents) OnRogueResolved(s dhcp.RogueServer) { e.resolved = append(e.resolved, s.IP) }

func (e *rogueEvents) want(t *testing.T, step string, detected, resolved int) {
	t.Helper()
	if len(e.detected) != detected || len(e.resolved) != resolved {
		t.Fatalf("%s: detected %v resolved %v, want %d and %d", step, e.detected, e.resolved, detected, resolved)
	}
}

func newListenedDetector(alert bool, quiet time.Duration) (*dhcp.RogueDetector, *rogueEvents) {
	rd := dhcp.NewRogueDetector(&dhcp.RogueDetectorConfig{
		Interface: "eth0", KnownServers: []string{"10.0.0.2"}, AlertOnDetection: alert,
	}, dhcp.WithQuietWindow(quiet))
	events := &rogueEvents{}
	rd.SetListener(events)
	return rd, events
}

// An unauthorized server is reported once however often it offers, and
// resolved once it has been quiet for the window; an authorized one never.
func TestRogueReportedOnceAndResolvedAfterQuietWindow(t *testing.T) {
	t.Parallel()
	rd, events := newListenedDetector(true, time.Minute)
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
	rd, events := newListenedDetector(true, time.Minute)
	rd.RecordDetectedServer("10.0.0.3", "02:00:00:00:00:03")
	rd.UpdateKnownServers([]string{"10.0.0.2", "10.0.0.3"})
	events.want(t, "authorized", 1, 1)
	rd.UpdateKnownServers([]string{"10.0.0.2"})
	events.want(t, "deauthorized", 2, 1)
}

// With alerting off nothing is reported; turning it on reports a rogue still
// offering, and turning it off resolves it.
func TestRogueFollowsAlertOnDetection(t *testing.T) {
	t.Parallel()
	rd, events := newListenedDetector(false, time.Minute)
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
	rd, events := newListenedDetector(true, time.Minute)
	rd.Restore([]string{"10.0.0.3", "10.0.0.4"})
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
	rd, events := newListenedDetector(true, time.Minute)
	rd.Restore([]string{"10.0.0.2", "10.0.0.3"}) // .2 is on the known list
	events.want(t, "authorized", 0, 1)

	rd, events = newListenedDetector(false, time.Minute)
	rd.Restore([]string{"10.0.0.3"})
	events.want(t, "alerting off", 0, 1)
}
