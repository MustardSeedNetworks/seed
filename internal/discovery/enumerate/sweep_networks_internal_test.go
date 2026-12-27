package enumerate

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/discovery"
	"github.com/MustardSeedNetworks/seed/internal/protocols/snmp"
)

const gatewayMAC = "02:00:00:00:00:AA"

// sweptSite is a scanner after a sweep of 192.0.2.0/24 that heard the gateway and one device.
func sweptSite() *ARPScanner {
	now := time.Now()
	s := sweptScanner(map[string]bool{"192.0.2.1": true, "192.0.2.5": false, "192.0.2.6": false})
	s.whole = []netip.Prefix{netip.MustParsePrefix("192.0.2.0/24")}
	s.entries = map[string]*ARPEntry{
		"192.0.2.1": {IP: "192.0.2.1", MAC: gatewayMAC, State: neighStale, LastSeen: now},
		"192.0.2.5": {IP: "192.0.2.5", MAC: "02:00:00:00:00:05", State: neighReachable, LastSeen: now},
		"192.0.2.6": {IP: "192.0.2.6", MAC: "02:00:00:00:00:06", State: neighStale},
	}
	return s
}

func TestWhichNetworksASweepCovers(t *testing.T) {
	site := discovery.DeviceNetwork{Prefix: "192.0.2.0/24", GatewayMAC: gatewayMAC}
	own := []net.IP{net.ParseIP("192.0.2.7")}
	for name, tc := range map[string]struct {
		change  func(*ARPScanner)
		covered bool
		known   bool
	}{
		"a device other than the gateway was heard": {func(*ARPScanner) {}, true, true},
		"only the gateway was heard":                {func(s *ARPScanner) { delete(s.entries, "192.0.2.5") }, false, true},
		"only this computer was heard": {func(s *ARPScanner) {
			s.entries["192.0.2.7"] = &ARPEntry{IP: "192.0.2.7", State: neighPermanent, LastSeen: time.Now()}
			delete(s.entries, "192.0.2.5")
		}, false, true},
		"only an entry set by hand":      {func(s *ARPScanner) { s.entries["192.0.2.5"].State = neighPermanent }, false, true},
		"swept in part":                  {func(s *ARPScanner) { s.whole = nil }, false, true},
		"the table cannot be read":       {func(s *ARPScanner) { s.neighbourProblem = "hidden" }, false, true},
		"the gateway was not heard":      {func(s *ARPScanner) { s.entries["192.0.2.1"].LastSeen = time.Time{} }, false, false},
		"another address of the gateway": {func(s *ARPScanner) { s.entries["192.0.2.5"].MAC = gatewayMAC }, false, true},
		"the gateway was set by hand": {func(s *ARPScanner) {
			s.entries["192.0.2.1"].State, s.swept["192.0.2.1"] = neighPermanent, false
		}, false, false},
		"no gateway":                {func(s *ARPScanner) { delete(s.entries, "192.0.2.1") }, false, false},
		"routers share the address": {func(s *ARPScanner) { s.entries["192.0.2.1"].MAC = "00:00:5E:00:01:0A" }, false, false},
	} {
		t.Run(name, func(t *testing.T) {
			s := sweptSite()
			tc.change(s)
			got := s.networks("192.0.2.1", own)
			if tc.covered {
				require.Equal(t, []discovery.DeviceNetwork{site}, got.covered)
			} else {
				require.Empty(t, got.covered)
			}
			require.Equal(t, tc.known, got.of("192.0.2.5") == site)
			require.Equal(t, tc.known, got.of("192.0.2.5") != discovery.DeviceNetwork{})
		})
	}
}

// Behind a router there is no ARP: what cannot be read there does not matter, and a
// wide network is one network for each /24.
func TestTheNetworksBehindARouter(t *testing.T) {
	s := sweptSite()
	require.NoError(t, s.SetTargetNetworks([]string{"10.1.0.0/16", "10.2.0.0/28"}))
	s.neighbourProblem = "hidden"
	s.whole = append(s.whole, netip.MustParsePrefix("10.1.7.0/24"), netip.MustParsePrefix("10.1.8.0/24"),
		netip.MustParsePrefix("10.2.0.0/28"))
	for _, ip := range []string{"10.1.7.9", "10.1.9.9", "10.2.0.3"} {
		s.entries[ip] = &ARPEntry{IP: ip, State: "PING_ONLY", LastSeen: time.Now()}
	}
	got := s.networks("192.0.2.1", nil)
	require.Equal(t, []discovery.DeviceNetwork{
		{Prefix: "10.1.7.0/24", GatewayMAC: gatewayMAC}, {Prefix: "10.2.0.0/28", GatewayMAC: gatewayMAC},
	}, got.covered)
	require.Equal(t, "10.1.9.0/24", got.of("10.1.9.9").Prefix)
	require.Equal(t, "10.2.0.0/28", got.of("10.2.0.3").Prefix)
	require.Zero(t, got.of(""))
}

type sweepRecorder struct{ sweeps []discovery.DeviceSweep }

func (r *sweepRecorder) PersistSweep(_ context.Context, sweep discovery.DeviceSweep) error {
	r.sweeps = append(r.sweeps, sweep)
	return nil
}

func (*sweepRecorder) StoredAddresses(context.Context) ([]string, error) { return nil, nil }
func (*sweepRecorder) StoredIPv6(context.Context, string) ([]discovery.IPv6Address, error) {
	return nil, nil
}

// A device stays in memory for a day after it has gone, and is saved with each sweep.
func TestASweepSaysWhichDevicesItHeard(t *testing.T) {
	d, stored := NewDeviceDiscovery("lo"), &sweepRecorder{}
	d.arpScanner = sweptSite()
	d.arpScanner.notAsked = []string{"10.1.0.9"}
	d.SetDBWriter(stored)
	d.SetGatewayLookup(func(iface string) (string, error) {
		require.Equal(t, "lo", iface)
		return "192.0.2.1", nil
	})
	gone := &DiscoveredDevice{MAC: "02:00:00:00:00:06", IP: "192.0.2.6", LastSeen: time.Now().Add(-time.Hour)}
	d.devices[gone.MAC] = gone

	d.aggregateResults(time.Now(), ndpSweep{})

	require.Len(t, stored.sweeps, 1)
	sweep := stored.sweeps[0]
	require.Len(t, sweep.Devices, 3)
	require.Contains(t, sweep.Devices, gone)
	require.Len(t, sweep.Heard, 2)
	require.NotContains(t, sweep.Heard, gone)
	for device, hearing := range sweep.Heard {
		require.Equal(t, discovery.DeviceNetwork{Prefix: "192.0.2.0/24", GatewayMAC: gatewayMAC}, device.Place.Network)
		require.False(t, hearing.SNMPOnly)
	}
	require.Len(t, sweep.Covered, 1)
	require.Equal(t, []string{"10.1.0.9"}, sweep.NotAsked)
}

func TestASweepSaysWhoAnsweredSNMPOnlyAndWhetherItCouldAsk(t *testing.T) {
	const quiet, pinged = "10.51.0.7", "10.51.0.8"
	d, stored := NewDeviceDiscovery("lo"), &sweepRecorder{}
	d.SetDBWriter(stored)
	s := d.arpScanner
	sweep := func() discovery.DeviceSweep {
		began := time.Now()
		s.entries = map[string]*ARPEntry{pinged: {IP: pinged, State: "PING_ONLY", LastSeen: time.Now()}}
		_, target, err := net.ParseCIDR("10.51.0.0/24")
		require.NoError(t, err)
		for _, entry := range s.probeSilentTargets(
			t.Context(), []PingResult{{IP: quiet}}, []*net.IPNet{target}, nil) {
			s.entries[entry.IP] = entry
		}
		d.aggregateResults(began, ndpSweep{})
		return stored.sweeps[len(stored.sweeps)-1]
	}
	require.True(t, sweep().NoSNMP, "no source of credentials")

	query := &recordingQuery{sysNames: map[string]string{quiet: "core-sw-07"}}
	s.snmpProber = &snmpProber{
		creds: stubSNMPCreds{session: communitySession()}, query: query.query, interval: time.Millisecond,
	}
	got := sweep()
	require.False(t, got.NoSNMP)
	require.Len(t, got.Heard, 2)
	for device, hearing := range got.Heard {
		require.Equal(t, device.IP == quiet, hearing.SNMPOnly, device.IP)
	}

	require.Empty(t, got.NotAsked)
	partly := communitySession()
	partly.Incomplete = true
	s.snmpProber.creds = stubSNMPCreds{session: partly}
	require.Equal(t, []string{quiet}, sweep().NotAsked, "a credential could not be read")

	s.snmpProber.creds = stubSNMPCreds{session: &snmp.Session{}}
	require.True(t, sweep().NoSNMP, "the last credential was removed")
}

// Silence means nothing at an address that was not asked, as beyond the limit of a
// sweep. With no credential, nobody is asked at the next sweep either.
func TestWhichSilentAddressesWereNotAsked(t *testing.T) {
	var swept []PingResult
	for i := range snmpProbeMaxHosts + 2 {
		swept = append(swept, PingResult{IP: fmt.Sprintf("10.60.%d.%d", i/250, i%250+1)})
	}
	all := len(swept)
	_, target, err := net.ParseCIDR("10.60.0.0/16")
	require.NoError(t, err)
	stopped, stop := context.WithCancel(t.Context())
	stop()
	withoutCredential := &snmpProber{creds: stubSNMPCreds{session: snmp.NewSession(&config.SNMPConfig{})}}
	withCredential := &snmpProber{creds: stubSNMPCreds{session: communitySession()}}
	for name, tc := range map[string]struct {
		ctx    context.Context
		prober *snmpProber
		want   int
	}{
		"beyond the limit":                    {t.Context(), withCredential, 2},
		"the time ran out":                    {stopped, withCredential, all},
		"credentials not readable":            {t.Context(), &snmpProber{creds: stubSNMPCreds{err: errors.New("locked")}}, all},
		"no credential":                       {t.Context(), withoutCredential, 0},
		"the time ran out, and no credential": {stopped, withoutCredential, 0},
		"no SNMP":                             {t.Context(), nil, 0},
	} {
		t.Run(name, func(t *testing.T) {
			s := sweptScanner(nil)
			if tc.prober != nil {
				tc.prober.query, tc.prober.interval = (&recordingQuery{}).query, time.Microsecond
				s.snmpProber = tc.prober
			}
			s.probeSilentTargets(tc.ctx, swept, []*net.IPNet{target}, nil)
			require.Len(t, s.addressesNotAsked(), tc.want)
		})
	}
}
