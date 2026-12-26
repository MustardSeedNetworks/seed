package database_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/database/dbtest"
	"github.com/MustardSeedNetworks/seed/internal/discovery"
	"github.com/MustardSeedNetworks/seed/internal/security/vulntriage"
)

const (
	movedMAC = "02:00:00:00:00:01"
	movedIP  = "192.0.2.7"
	movedCVE = "CVE-2099-0001"
	otherCVE = "CVE-2099-0002"
)

// moveTest has one device at movedIP, heard in site A both with and without its MAC
// address.
type moveTest struct {
	*testing.T

	db  *database.DB
	now time.Time
	// ids are the stored devices by MAC address.
	ids map[string]string
}

func newMoveTest(t *testing.T) *moveTest {
	s := &moveTest{t, dbtest.Open(t), time.Now().UTC().Truncate(time.Second), map[string]string{}}
	s.hear(movedMAC, siteA(), s.now)
	s.hear("", siteA(), s.now)
	return s
}

func siteB() discovery.DeviceNetwork {
	return discovery.DeviceNetwork{Prefix: siteA().Prefix, GatewayMAC: "02:00:00:00:00:BB"}
}

func (s *moveTest) hear(mac string, network discovery.DeviceNetwork, at time.Time) {
	s.Helper()
	rec := database.DeviceSweep{At: at, Devices: []database.SweptDevice{
		{
			Heard: true,
			Device: database.Device{
				ID:         mac,
				MACAddress: mac,
				IPAddress:  movedIP,
				LastSeen:   at,
				Place:      discovery.Place{Network: network},
			},
		},
	}}
	require.NoError(s, s.db.Devices().RecordSweep(s.Context(), rec))
	s.ids[mac] = rec.Devices[0].Device.ID
}

func (s *moveTest) scan(mac string, at time.Time, cves ...string) {
	s.Helper()
	var findings []database.VulnerabilityFinding
	for _, cve := range cves {
		findings = append(findings, database.VulnerabilityFinding{CVEID: cve, Severity: "critical"})
	}
	require.NoError(s, s.db.Vulnerabilities().RecordScan(s.Context(), s.ids[mac], findings, at))
}

func (s *moveTest) finding(mac, cve string) vulntriage.Finding {
	s.Helper()
	all, err := s.db.Vulnerabilities().ListFindings(s.Context(), vulntriage.ListOptions{})
	require.NoError(s, err)
	for _, f := range all {
		if f.DeviceID == s.ids[mac] && f.CVEID == cve {
			return f
		}
	}
	require.FailNow(s, "no such finding", "%s on %q", cve, mac)
	return vulntriage.Finding{}
}

func (s *moveTest) history(mac, cve string) []vulntriage.StatusChange {
	s.Helper()
	changes, err := s.db.Vulnerabilities().History(s.Context(), s.finding(mac, cve).ID)
	require.NoError(s, err)
	return changes
}

// decide is a person's decision on movedCVE.
func (s *moveTest) decide(mac string, to vulntriage.Status, note string, at time.Time) {
	s.Helper()
	require.NoError(s, s.db.Vulnerabilities().SetStatus(
		s.Context(), s.finding(mac, movedCVE).ID, to, "alice", note, at))
}

// requireStays scans the device with its MAC address: the finding on the record
// without one must not change.
func (s *moveTest) requireStays(want vulntriage.Status) {
	s.Helper()
	s.scan(movedMAC, s.now, movedCVE)
	f := s.finding("", movedCVE)
	require.Equal(s, want, f.Status)
	require.Empty(s, f.MovedTo)
}

func TestAScanMovesTheFindingsOfTheRecordWithoutMAC(t *testing.T) {
	t.Parallel()
	s := newMoveTest(t)
	s.scan("", s.now.Add(-time.Hour), movedCVE, otherCVE)
	s.scan(movedMAC, s.now, movedCVE)

	require.Equal(t, vulntriage.StatusNew, s.finding(movedMAC, movedCVE).Status, "still wrong")
	for _, cve := range []string{movedCVE, otherCVE} {
		f := s.finding("", cve)
		require.Equal(t, vulntriage.StatusResolved, f.Status)
		require.Equal(t, movedMAC, f.MovedTo)
		require.Equal(t, s.now, *f.ResolvedAt)
		require.Equal(t, []vulntriage.StatusChange{{
			From: vulntriage.StatusNew, To: vulntriage.StatusResolved, ChangedAt: s.now, MovedTo: movedMAC,
		}}, s.history("", cve))
	}
}

func TestRepeatedScansDoNotMoveAFindingBackAndForth(t *testing.T) {
	t.Parallel()
	s := newMoveTest(t)
	s.scan("", s.now.Add(-time.Hour), movedCVE)
	for i := range 5 {
		at := s.now.Add(time.Duration(i) * time.Minute)
		s.scan(movedMAC, at, movedCVE)
		s.scan("", at.Add(30*time.Second), movedCVE)
		require.Equal(t, movedMAC, s.finding("", movedCVE).MovedTo)
		require.Equal(t, s.now, *s.finding("", movedCVE).ResolvedAt)
	}
	require.Len(t, s.history("", movedCVE), 1)
	require.Equal(t, vulntriage.StatusNew, s.finding(movedMAC, movedCVE).Status)

	s.scan("", s.now.Add(time.Hour), movedCVE, otherCVE)
	require.Equal(t, vulntriage.StatusNew, s.finding("", otherCVE).Status, "this one has not moved")
}

// From here on the record without a MAC address may be all that is left of the device,
// or another device.
func TestAMovedFindingOpensAgainWhenTheRecordsAreNoLongerOneDevice(t *testing.T) {
	t.Parallel()
	later := 25 * time.Hour
	for name, change := range map[string]func(*moveTest){
		"not heard with its MAC address for a day": func(*moveTest) {},
		"now at another site":                      func(s *moveTest) { s.hear(movedMAC, siteB(), s.now.Add(later)) },
		"another device had the address too": func(s *moveTest) {
			s.hear(movedMAC, siteA(), s.now.Add(later))
			s.hear(quietMAC, siteA(), s.now.Add(later))
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newMoveTest(t)
			s.scan("", s.now.Add(-time.Hour), movedCVE)
			s.scan(movedMAC, s.now, movedCVE)
			s.scan("", s.now.Add(time.Minute), movedCVE)
			require.Equal(t, vulntriage.StatusResolved, s.finding("", movedCVE).Status)

			s.hear("", siteA(), s.now.Add(later))
			change(s)
			s.scan("", s.now.Add(later), movedCVE)
			reopened := s.finding("", movedCVE)
			require.Equal(t, vulntriage.StatusNew, reopened.Status)
			require.Empty(t, reopened.MovedTo)

			s.scan("", s.now.Add(later+time.Minute))
			resolved := s.finding("", movedCVE)
			require.Equal(t, vulntriage.StatusResolved, resolved.Status)
			require.Empty(t, resolved.MovedTo, "this time a scan did not find it")
		})
	}
}

func TestFindingsStayWhenTheNetworkIsNotKnown(t *testing.T) {
	t.Parallel()
	for _, mac := range []string{"", movedMAC} {
		s := newMoveTest(t)
		s.hear(mac, discovery.DeviceNetwork{}, s.now)
		s.scan("", s.now.Add(-time.Hour), movedCVE)
		s.requireStays(vulntriage.StatusNew)
	}
}

func TestFindingsStayWhenTheNetworkIsAnother(t *testing.T) {
	t.Parallel()
	s := newMoveTest(t)
	s.hear("", siteB(), s.now)
	s.scan("", s.now.Add(-time.Hour), movedCVE)
	s.requireStays(vulntriage.StatusNew)
}

func TestFindingsStayWhenTheRecordWasNotHeardForADay(t *testing.T) {
	t.Parallel()
	for _, quiet := range []string{"", movedMAC} {
		s := newMoveTest(t)
		_, err := s.db.Exec(t.Context(), `UPDATE devices SET last_seen = ? WHERE id = ?`,
			s.now.Add(-24*time.Hour-time.Second).Format(time.RFC3339), s.ids[quiet])
		require.NoError(t, err)
		s.scan("", s.now.Add(-time.Hour), movedCVE)
		s.requireStays(vulntriage.StatusNew)
	}
}

func TestFindingsStayWhenTwoDevicesHadTheAddress(t *testing.T) {
	t.Parallel()
	for _, network := range []discovery.DeviceNetwork{siteA(), {}} {
		s := newMoveTest(t)
		s.hear(quietMAC, network, s.now.Add(-23*time.Hour))
		s.scan("", s.now.Add(-time.Hour), movedCVE)
		s.requireStays(vulntriage.StatusNew)
	}

	s := newMoveTest(t)
	s.hear(quietMAC, siteB(), s.now)
	s.scan("", s.now.Add(-time.Hour), movedCVE)
	s.scan(movedMAC, s.now, movedCVE)
	require.Equal(t, movedMAC, s.finding("", movedCVE).MovedTo, "the other device is at another site")
}

func TestFindingsNewerThanTheScanStay(t *testing.T) {
	t.Parallel()
	s := newMoveTest(t)
	s.scan("", s.now, movedCVE)
	s.requireStays(vulntriage.StatusNew)
}

func TestIgnoredFindingsStay(t *testing.T) {
	t.Parallel()
	s := newMoveTest(t)
	s.scan("", s.now.Add(-time.Hour), movedCVE)
	s.decide("", vulntriage.StatusIgnored, "not reachable", s.now)
	s.requireStays(vulntriage.StatusIgnored)
	require.Equal(t, vulntriage.StatusNew, s.finding(movedMAC, movedCVE).Status)
}

func TestAnAcknowledgedFindingStaysAcknowledged(t *testing.T) {
	t.Parallel()
	s := newMoveTest(t)
	s.scan("", s.now.Add(-2*time.Hour), movedCVE, otherCVE)
	decided := s.now.Add(-time.Hour)
	s.decide("", vulntriage.StatusAcknowledged, "patch on Friday", decided)
	s.scan(movedMAC, s.now, movedCVE, otherCVE)

	require.Equal(t, movedMAC, s.finding("", movedCVE).MovedTo)
	require.Equal(t, vulntriage.StatusAcknowledged, s.finding(movedMAC, movedCVE).Status)
	require.Equal(t, vulntriage.StatusNew, s.finding(movedMAC, otherCVE).Status)
	require.Equal(t, []vulntriage.StatusChange{{
		From: vulntriage.StatusNew, To: vulntriage.StatusAcknowledged,
		Actor: "alice", Reason: "patch on Friday", ChangedAt: decided,
	}}, s.history(movedMAC, movedCVE), "who decided it, when and why")
}

func TestADecisionOnTheDeviceItselfCounts(t *testing.T) {
	t.Parallel()
	for name, reopen := range map[string]bool{"ignored": false, "reopened": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newMoveTest(t)
			s.hear(movedMAC, siteB(), s.now) // not moved yet
			s.scan("", s.now.Add(-3*time.Hour), movedCVE)
			s.scan(movedMAC, s.now.Add(-3*time.Hour), movedCVE)
			s.decide("", vulntriage.StatusAcknowledged, "", s.now.Add(-2*time.Hour))
			s.decide(movedMAC, vulntriage.StatusIgnored, "not reachable", s.now.Add(-time.Hour))
			want := vulntriage.StatusIgnored
			if reopen {
				want = vulntriage.StatusNew
				s.decide(movedMAC, want, "", s.now.Add(-time.Hour))
			}
			s.hear(movedMAC, siteA(), s.now)
			s.scan(movedMAC, s.now, movedCVE)
			require.Equal(t, movedMAC, s.finding("", movedCVE).MovedTo)
			require.Equal(t, want, s.finding(movedMAC, movedCVE).Status)
		})
	}
}
