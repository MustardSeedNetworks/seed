package radio

import (
	"errors"
	"net/netip"
	"testing"

	wificapture "github.com/MustardSeedNetworks/seed/internal/wifi/capture"
)

type fakeRoutes struct {
	defaults []defaultRoute
	via      iface
	holds    string // the card's own address
	err      error
}

func (f fakeRoutes) Defaults() ([]defaultRoute, error) { return f.defaults, f.err }
func (f fakeRoutes) Via(netip.Addr) (iface, error)     { return f.via, f.err }

func (f fakeRoutes) Holds(_ string, addr netip.Addr) (bool, error) {
	return addr.String() == f.holds, nil
}

func card(name string) iface   { return iface{name: name, real: true, up: true} }
func tunnel(name string) iface { return iface{name: name, up: true} }

func TestUplink(t *testing.T) {
	wifi, cable := card("wlan0"), card("eth0")
	unplugged := iface{name: "eth0", real: true}
	bridge := iface{name: "br0", bridge: true, up: true}
	for _, tt := range []struct {
		name   string
		routes []defaultRoute
		want   wificapture.Uplink
		other  bool
	}{
		{"none", nil, wificapture.UplinkNone, false},
		{"only Wi-Fi", []defaultRoute{{iface: wifi, metric: 600}}, wificapture.UplinkCard, false},
		{
			"the cable first",
			[]defaultRoute{{iface: wifi, metric: 600}, {iface: cable, metric: 100}},
			wificapture.UplinkElsewhere, true,
		},
		{
			"Wi-Fi first",
			[]defaultRoute{{iface: wifi, metric: 50}, {iface: cable, metric: 100}},
			wificapture.UplinkCard, true,
		},
		{
			"IPv6 by Wi-Fi alone",
			[]defaultRoute{{iface: cable, metric: 100}, {iface: wifi, ipv6: true, metric: 600}},
			wificapture.UplinkCard, true,
		},
		{
			"the cable is out",
			[]defaultRoute{{iface: unplugged, metric: 100}, {iface: wifi, metric: 600}},
			wificapture.UplinkCard, false,
		},
		{
			"a tunnel over Wi-Fi",
			[]defaultRoute{{iface: tunnel("wg0"), metric: 1}, {iface: wifi, metric: 600}},
			wificapture.UplinkCard, false,
		},
		{"a bridge on the cable", []defaultRoute{{iface: bridge, metric: 100}}, wificapture.UplinkElsewhere, true},
	} {
		host := fakeRoutes{defaults: tt.routes}
		if got, err := uplink(host, "wlan0"); err != nil || got != tt.want {
			t.Errorf("%s: uplink = %v, %v, want %v", tt.name, got, err, tt.want)
		}
		if got := otherWayOut(host, "wlan0"); got != tt.other {
			t.Errorf("%s: other way out = %v", tt.name, got)
		}
	}
	unread := fakeRoutes{err: errors.New("unread"), defaults: []defaultRoute{{iface: cable}}}
	if _, err := uplink(unread, "wlan0"); err == nil || otherWayOut(unread, "wlan0") {
		t.Error("routes that cannot be read count as a way out")
	}
}

func TestWaysOutAreToldApart(t *testing.T) {
	host := fakeRoutes{defaults: []defaultRoute{
		{iface: card("wlan0")}, {iface: tunnel("wg0")}, {iface: card("eth0"), ipv6: true},
	}}
	if got, err := waysOut(host, "wlan0"); err != nil || got != (wificapture.WaysOut{IPv6: true}) {
		t.Errorf("ways out %+v, %v", got, err)
	}
	if _, err := waysOut(fakeRoutes{err: errors.New("unread")}, "wlan0"); err == nil {
		t.Error("routes that cannot be read are no answer")
	}
}

func TestRequestPath(t *testing.T) {
	const onCable, onWiFi, client = "192.0.2.10", "198.51.100.10", "203.0.113.5"
	for _, tt := range []struct {
		name        string
		local, peer string
		via         iface
		err         error
		want        Path
	}{
		{"by cable", onCable, client, card("eth0"), nil, PathElsewhere},
		{"to the card's address", onWiFi, client, card("eth0"), nil, PathCard},
		{"to the card's address, mapped", "::ffff:" + onWiFi, client, card("eth0"), nil, PathCard},
		{"answers leave by the card", onCable, client, card("wlan0"), nil, PathCard},
		{"a program on this host", "127.0.0.1", "127.0.0.1", card("eth0"), nil, PathUnknown},
		{"this host's own address", onCable, onCable, card("eth0"), nil, PathUnknown},
		{"by a tunnel", onCable, client, tunnel("wg0"), nil, PathUnknown},
		{"by a container bridge", onCable, client, iface{name: "docker0", bridge: true, up: true}, nil, PathUnknown},
		{"no route", onCable, client, iface{}, errors.New("no route"), PathUnknown},
	} {
		host := fakeRoutes{via: tt.via, err: tt.err, holds: onWiFi}
		got := requestPath(host, "wlan0", netip.MustParseAddr(tt.local), netip.MustParseAddr(tt.peer))
		if got != tt.want {
			t.Errorf("%s: %v, want %v", tt.name, got, tt.want)
		}
	}
	if got := requestPath(fakeRoutes{via: card("eth0")}, "wlan0", netip.Addr{}, netip.Addr{}); got != PathUnknown {
		t.Errorf("a connection with no addresses: %v", got)
	}
}
