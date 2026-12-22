package discovery_test

import (
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/discovery"
	"github.com/MustardSeedNetworks/seed/internal/protocols/snmp"
)

// polled is an SNMP-polled device holding addrs, each "address/prefix" on
// ifIndex 1; routing gives it a route to a remote network, which makes it a
// router.
func polled(name string, routing bool, addrs ...string) *discovery.DiscoveredDevice {
	data := &discovery.SNMPFullData{
		System:     &snmp.SystemInfo{SysName: name},
		Interfaces: []discovery.SNMPInterface{{Index: 1, Name: "eth0"}},
	}
	for _, a := range addrs {
		addr, bits, _ := strings.Cut(a, "/")
		prefix, _ := strconv.Atoi(bits)
		data.IPAddresses = append(data.IPAddresses, discovery.SNMPIPAddress{Address: addr, Prefix: prefix, IfIndex: 1})
	}
	if routing {
		data.Routing = []discovery.SNMPRoute{
			{Destination: "192.168.50.0", Prefix: 24, NextHop: "10.0.0.254", Type: "remote"},
		}
	}
	ip, _, _ := strings.Cut(addrs[0], "/")
	return &discovery.DiscoveredDevice{MAC: "02:00:00:00:00:" + name, IP: ip, SNMPData: data}
}

// badMasks scans devices with gateway as the seed host's gateway and returns
// the bad-mask problems by address.
func badMasks(
	t *testing.T,
	gateway string,
	devices ...*discovery.DiscoveredDevice,
) map[string]discovery.NetworkProblem {
	t.Helper()
	d := discovery.NewProblemDetector()
	d.SetGatewaySource(func() string { return gateway })
	result, err := d.Scan(t.Context(), devices)
	require.NoError(t, err)
	out := map[string]discovery.NetworkProblem{}
	for _, p := range result.Problems {
		if p.Type == discovery.ProblemTypeBadMask {
			out[p.IPAddress] = p
		}
	}
	return out
}

func TestBadMask(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		gateway string
		devices []*discovery.DiscoveredDevice
		// want maps each flagged address to the source its reference names.
		want map[string]string
	}{
		{
			name: "majority with a quorum flags the odd mask",
			devices: []*discovery.DiscoveredDevice{
				polled("h1", false, "10.0.0.2/24"), polled("h2", false, "10.0.0.3/24"),
				polled("h3", false, "10.0.0.4/24"), polled("a", false, "10.0.0.20/16"),
			},
			want: map[string]string{"10.0.0.20": "3 of 3 neighbours"},
		},
		{
			name:    "the gateway decides over the majority",
			gateway: "10.0.0.1",
			devices: []*discovery.DiscoveredDevice{
				polled("gw", false, "10.0.0.1/24"), polled("h1", false, "10.0.0.2/25"),
				polled("h2", false, "10.0.0.3/25"), polled("a", false, "10.0.0.20/24"),
			},
			want: map[string]string{"10.0.0.2": "the gateway 10.0.0.1", "10.0.0.3": "the gateway 10.0.0.1"},
		},
		{
			name: "a single neighbour is no quorum",
			devices: []*discovery.DiscoveredDevice{
				polled("h1", false, "10.0.0.2/24"), polled("a", false, "10.0.0.20/16"),
			},
			want: map[string]string{},
		},
		{
			name: "a tie gives no finding",
			devices: []*discovery.DiscoveredDevice{
				polled("h1", false, "10.0.0.2/24"), polled("h2", false, "10.0.0.3/16"),
				polled("a", false, "10.0.0.20/20"),
			},
			want: map[string]string{},
		},
		{
			name: "as many neighbours agreeing with the address is no majority",
			devices: []*discovery.DiscoveredDevice{
				polled("h1", false, "10.0.0.2/24"), polled("h2", false, "10.0.0.3/24"),
				polled("h3", false, "10.0.0.4/16"), polled("h4", false, "10.0.0.5/16"),
				polled("a", false, "10.0.0.20/16"),
			},
			// a and each /16 neighbour see two /24 and two /16 peers; each
			// /24 neighbour sees three /16 against one /24.
			want: map[string]string{"10.0.0.2": "3 of 4 neighbours", "10.0.0.3": "3 of 4 neighbours"},
		},
		{
			name: "point-to-point and host addresses are not judged",
			devices: []*discovery.DiscoveredDevice{
				polled("h1", false, "10.0.0.2/24"), polled("h2", false, "10.0.0.3/24"),
				polled("h3", false, "10.0.0.4/24"),
				polled("p2p", false, "10.0.0.20/31"), polled("host", false, "10.0.0.21/32"),
			},
			want: map[string]string{},
		},
		{
			name: "loopback, link-local and unknown prefixes are not judged",
			devices: []*discovery.DiscoveredDevice{
				polled("h1", false, "10.0.0.2/24", "127.0.0.1/8"), polled("h2", false, "10.0.0.3/24", "169.254.1.2/16"),
				polled("h3", false, "10.0.0.4/24", "127.0.0.1/16"), polled("a", false, "10.0.0.20/0", "169.254.1.3/24"),
			},
			want: map[string]string{},
		},
		{
			name: "a router is never judged by the majority",
			devices: []*discovery.DiscoveredDevice{
				polled("h1", false, "10.0.0.2/24"), polled("h2", false, "10.0.0.3/24"),
				polled("h3", false, "10.0.0.4/24"), polled("r", true, "10.0.0.1/16"),
			},
			// The router decides the hosts' network for them.
			want: map[string]string{
				"10.0.0.2": "the router 10.0.0.1", "10.0.0.3": "the router 10.0.0.1", "10.0.0.4": "the router 10.0.0.1",
			},
		},
		{
			name: "when every device routes only the odd one is flagged",
			devices: []*discovery.DiscoveredDevice{
				polled("h1", true, "10.0.0.2/24"), polled("h2", true, "10.0.0.3/24"),
				polled("h3", true, "10.0.0.4/24"), polled("a", true, "10.0.0.20/16"),
			},
			want: map[string]string{"10.0.0.20": "3 routers"},
		},
		{
			name: "two routers that disagree do not judge each other",
			devices: []*discovery.DiscoveredDevice{
				polled("r1", true, "10.0.0.2/24"), polled("r2", true, "10.0.0.20/16"),
			},
			want: map[string]string{},
		},
		{
			name:    "the gateway is never judged",
			gateway: "10.0.0.1",
			devices: []*discovery.DiscoveredDevice{
				polled("gw", true, "10.0.0.1/24"), polled("r1", true, "10.0.0.2/16"),
				polled("r2", true, "10.0.0.3/16"), polled("r3", true, "10.0.0.4/16"),
			},
			want: map[string]string{
				"10.0.0.2": "the gateway 10.0.0.1",
				"10.0.0.3": "the gateway 10.0.0.1",
				"10.0.0.4": "the gateway 10.0.0.1",
			},
		},
		{
			name:    "every device routing, the gateway still decides",
			gateway: "10.0.0.1",
			devices: []*discovery.DiscoveredDevice{
				polled("gw", true, "10.0.0.1/24"), polled("h1", true, "10.0.0.2/24"),
				polled("a", true, "10.0.0.20/16"),
			},
			want: map[string]string{"10.0.0.20": "the gateway 10.0.0.1"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := badMasks(t, tt.gateway, tt.devices...)
			sources := map[string]string{}
			for addr, p := range got {
				sources[addr], _ = p.Metadata[discovery.MetadataReferenceSource].(string)
			}
			require.Equal(t, tt.want, sources, "flagged %v", slices.Sorted(maps.Keys(got)))
		})
	}
}

// TestBadMaskRouterNeedsATransitRoute pins what makes a device a router: a
// remote route to a network other than the default. Hosts report a routing
// table too, with their connected networks and often a default route; a NIAC
// or net-snmp host doing that must still be judged by the majority.
func TestBadMaskRouterNeedsATransitRoute(t *testing.T) {
	t.Parallel()
	connected := discovery.SNMPRoute{Destination: "10.0.0.0", Prefix: 24, NextHop: "0.0.0.0", Type: "local"}
	defaultRoute := discovery.SNMPRoute{Destination: "0.0.0.0", Prefix: 0, NextHop: "10.0.0.1", Type: "remote"}
	transit := discovery.SNMPRoute{Destination: "192.168.50.0", Prefix: 24, NextHop: "10.0.0.254", Type: "remote"}
	tests := []struct {
		name   string
		routes []discovery.SNMPRoute
		want   map[string]string
	}{
		{
			name:   "connected routes only is a host",
			routes: []discovery.SNMPRoute{connected},
			want:   map[string]string{"10.0.0.20": "3 of 3 neighbours"},
		},
		{
			name:   "connected and default routes is a host",
			routes: []discovery.SNMPRoute{connected, defaultRoute},
			want:   map[string]string{"10.0.0.20": "3 of 3 neighbours"},
		},
		{
			name:   "a remote route to another network is a router",
			routes: []discovery.SNMPRoute{connected, defaultRoute, transit},
			want:   map[string]string{"10.0.0.20": "3 routers"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			devices := []*discovery.DiscoveredDevice{
				polled("h1", false, "10.0.0.2/24"), polled("h2", false, "10.0.0.3/24"),
				polled("h3", false, "10.0.0.4/24"), polled("a", false, "10.0.0.20/16"),
			}
			for _, d := range devices {
				d.SNMPData.Routing = tt.routes
			}
			sources := map[string]string{}
			for addr, p := range badMasks(t, "", devices...) {
				sources[addr], _ = p.Metadata[discovery.MetadataReferenceSource].(string)
			}
			require.Equal(t, tt.want, sources)
		})
	}
}

func TestBadMaskFinding(t *testing.T) {
	t.Parallel()
	got := badMasks(t, "10.0.0.1",
		polled("gw", false, "10.0.0.1/24"), polled("sw1", false, "10.0.0.20/16"))
	p, ok := got["10.0.0.20"]
	require.True(t, ok)
	require.Equal(t, discovery.ProblemCategoryAddressing, p.Category)
	require.Equal(t, "eth0", p.InterfaceName)
	require.InDelta(t, 16, p.CurrentValue, 0)
	require.InDelta(t, 24, p.ThresholdValue, 0)
	require.Equal(t, "10.0.0.20 on sw1 has mask /16 (255.255.0.0); the gateway 10.0.0.1 uses /24 "+
		"(255.255.255.0) on the same network.", p.Description)
}

// A bad mask is detected once, and resolved on the first scan after the
// interface is given the network's mask.
func TestBadMaskResolvesWhenFixed(t *testing.T) {
	t.Parallel()
	d := discovery.NewProblemDetector()
	d.SetGatewaySource(func() string { return "10.0.0.1" })
	l := &recordingListener{}
	d.AddListener(l)
	gw := polled("gw", false, "10.0.0.1/24")
	host := polled("a", false, "10.0.0.20/16")

	for range 2 {
		_, err := d.Scan(t.Context(), []*discovery.DiscoveredDevice{gw, host})
		require.NoError(t, err)
	}
	require.Len(t, l.detected, 1)
	require.Equal(t, discovery.ProblemTypeBadMask, l.detected[0].Type)
	require.Empty(t, l.resolved)

	host.SNMPData.IPAddresses[0].Prefix = 24
	_, err := d.Scan(t.Context(), []*discovery.DiscoveredDevice{gw, host})
	require.NoError(t, err)
	require.Len(t, l.resolved, 1)
	require.Equal(t, "10.0.0.20", l.resolved[0].IPAddress)
	require.Equal(t, discovery.ProblemStatusResolved, l.resolved[0].Status)
}

func TestSNMPv3DeviceAnsweringACommunity(t *testing.T) {
	t.Parallel()
	exposed := polled("core", false, "10.0.0.1/24")
	exposed.SNMPData.AnswersCommunity = true
	quiet := polled("edge", false, "10.0.0.2/24")

	d := discovery.NewProblemDetector()
	result, err := d.Scan(t.Context(), []*discovery.DiscoveredDevice{exposed, quiet})
	require.NoError(t, err)
	var found []discovery.NetworkProblem
	for _, p := range result.Problems {
		if p.Type == discovery.ProblemTypeSNMPCommunity {
			found = append(found, p)
		}
	}
	require.Len(t, found, 1)
	require.Equal(t, discovery.ProblemCategorySecurity, found[0].Category)
	require.Equal(t, "10.0.0.1", found[0].IPAddress)
	require.Contains(t, found[0].Description, "a configured community string")
}

func TestBadMaskEnded(t *testing.T) {
	t.Parallel()
	const ip = "10.0.0.20"
	gw := polled("gw", false, "10.0.0.1/24")
	unprofiled := &discovery.DiscoveredDevice{MAC: "02:00:00:00:00:aa", IP: ip}
	tests := []struct {
		name    string
		devices []*discovery.DiscoveredDevice
		want    bool
	}{
		{"mask matches the gateway's", []*discovery.DiscoveredDevice{gw, polled("a", false, ip+"/24")}, true},
		{"mask is still wrong", []*discovery.DiscoveredDevice{gw, polled("a", false, ip+"/16")}, false},
		{"device swept but not profiled", []*discovery.DiscoveredDevice{gw, unprofiled}, false},
		{"device not found", []*discovery.DiscoveredDevice{gw}, false},
		{"no peer profiled to compare with", []*discovery.DiscoveredDevice{polled("a", false, ip+"/24")}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			require.Equal(t, tt.want, discovery.BadMaskEnded(tt.devices, "10.0.0.1", ip))
		})
	}
}
