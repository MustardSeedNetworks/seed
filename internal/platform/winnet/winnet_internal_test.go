// SPDX-License-Identifier: BUSL-1.1

//go:build windows

package winnet

import (
	"encoding/json"
	"net/netip"
	"os/exec"
	"slices"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// sockaddr is addr as Windows hands it over.
func sockaddr(t *testing.T, addr string) windows.SocketAddress {
	t.Helper()
	parsed := netip.MustParseAddr(addr)
	raw := new(syscall.RawSockaddrAny)
	if parsed.Is4() {
		*(*windows.RawSockaddrInet4)(unsafe.Pointer(raw)) = windows.RawSockaddrInet4{
			Family: windows.AF_INET, Addr: parsed.As4(),
		}
		return windows.SocketAddress{Sockaddr: raw, SockaddrLength: int32(unsafe.Sizeof(windows.RawSockaddrInet4{}))}
	}
	*(*windows.RawSockaddrInet6)(unsafe.Pointer(raw)) = windows.RawSockaddrInet6{
		Family: windows.AF_INET6, Addr: parsed.As16(), Scope_id: 12,
	}
	return windows.SocketAddress{Sockaddr: raw, SockaddrLength: int32(unsafe.Sizeof(windows.RawSockaddrInet6{}))}
}

func dnsList(t *testing.T, addrs ...string) *windows.IpAdapterDnsServerAdapter {
	t.Helper()
	var first *windows.IpAdapterDnsServerAdapter
	for _, addr := range slices.Backward(addrs) {
		first = &windows.IpAdapterDnsServerAdapter{Address: sockaddr(t, addr), Next: first}
	}
	return first
}

func text(t *testing.T, s string) *uint16 {
	t.Helper()
	p, err := windows.UTF16PtrFromString(s)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func addrs(list []netip.Addr) []string {
	var out []string
	for _, a := range list {
		out = append(out, a.String())
	}
	return out
}

// Every server is kept, with a link-local one in the middle of the list, and
// only the addresses that nobody configured are left out.
func TestAdaptersKeepEveryDNSServer(t *testing.T) {
	t.Parallel()
	guid := []byte("{0}\x00")
	const name = "Conexión de área local"
	got := adaptersFrom(&windows.IpAdapterAddresses{
		AdapterName:  &guid[0],
		FriendlyName: text(t, name),
		OperStatus:   windows.IfOperStatusUp,
		Flags:        flagDHCPv4,
		Dhcpv4Server: sockaddr(t, "10.1.1.3"),
		FirstUnicastAddress: &windows.IpAdapterUnicastAddress{
			Address: sockaddr(t, "fe80::2"), OnLinkPrefixLength: 64,
			Next: &windows.IpAdapterUnicastAddress{
				Address: sockaddr(t, "10.9.9.9"), OnLinkPrefixLength: 16,
				PrefixOrigin: windows.IpPrefixOriginManual,
				Next: &windows.IpAdapterUnicastAddress{
					Address: sockaddr(t, "10.1.1.7"), OnLinkPrefixLength: 24,
					PrefixOrigin: windows.IpPrefixOriginDhcp,
				},
			},
		},
		FirstDnsServerAddress: dnsList(t, "10.1.1.1", "fe80::1", "fec0:0:0:ffff::1", "2001:db8::53", "127.0.0.1"),
	})
	if len(got) != 1 {
		t.Fatalf("adapters = %+v, want one", got)
	}
	want := []string{"10.1.1.1", "fe80::1%" + name, "2001:db8::53", "127.0.0.1"}
	if dns := addrs(got[0].DNS); !slices.Equal(dns, want) {
		t.Errorf("DNS = %q, want %q", dns, want)
	}
	if a := got[0]; a.Name != name || !a.Up || !a.DHCP || a.DHCPServer.String() != "10.1.1.3" {
		t.Errorf("adapter = %+v", a)
	}
	if ip := got[0].IPv4; len(ip) != 2 || ip[0].String() != "10.1.1.7/24" {
		t.Errorf("IPv4 = %v, want the address from DHCP first", ip)
	}
	if fixed := got[0].FixedIPv4; len(fixed) != 1 || fixed[0].String() != "10.9.9.9/16" {
		t.Errorf("fixed = %v, want the address set by hand", fixed)
	}
}

func TestAnUnansweredDHCPHasNoServer(t *testing.T) {
	t.Parallel()
	guid := []byte("{0}\x00")
	got := adaptersFrom(&windows.IpAdapterAddresses{
		AdapterName: &guid[0], FriendlyName: text(t, "Ethernet"),
		Dhcpv4Server: sockaddr(t, "255.255.255.255"),
	})
	if got[0].DHCPServer.IsValid() {
		t.Errorf("DHCP server = %s, want none", got[0].DHCPServer)
	}
}

func row(t *testing.T, index, metric uint32, destination, gateway string) windows.MibIpForwardRow2 {
	t.Helper()
	prefix := netip.MustParsePrefix(destination)
	r := windows.MibIpForwardRow2{InterfaceIndex: index, Metric: metric}
	r.DestinationPrefix.PrefixLength = uint8(prefix.Bits())
	r.DestinationPrefix.Prefix = *(*windows.RawSockaddrInet)(unsafe.Pointer(sockaddr(t, prefix.Addr().String()).Sockaddr))
	r.NextHop = *(*windows.RawSockaddrInet)(unsafe.Pointer(sockaddr(t, gateway).Sockaddr))
	return r
}

func TestRoutesAreInTheOrderWindowsPrefers(t *testing.T) {
	t.Parallel()
	adapters := []Adapter{
		{Name: "Ethernet", Index: 5, indexV6: 6, Up: true, metricV4: 50, metricV6: 10},
		{Name: "Wi-Fi", Index: 7, indexV6: 7, Up: true, metricV4: 10},
		{Name: "Unplugged", Index: 9},
	}
	got := routesFrom([]windows.MibIpForwardRow2{
		row(t, 9, 0, "0.0.0.0/0", "10.9.0.1"),
		row(t, 5, 0, "0.0.0.0/0", "10.5.0.1"),
		row(t, 7, 20, "0.0.0.0/0", "10.7.0.1"),
		row(t, 7, 256, "10.7.0.0/24", "0.0.0.0"),
		row(t, 6, 1, "::/0", "fe80::1"),
	}, adapters)
	want := []Route{
		{netip.MustParsePrefix("::/0"), netip.MustParseAddr("fe80::1%Ethernet"), "Ethernet", 1},
		{netip.MustParsePrefix("0.0.0.0/0"), netip.MustParseAddr("10.7.0.1"), "Wi-Fi", 20},
		{netip.MustParsePrefix("0.0.0.0/0"), netip.MustParseAddr("10.5.0.1"), "Ethernet", 0},
		{netip.MustParsePrefix("10.7.0.0/24"), netip.Addr{}, "Wi-Fi", 256},
	}
	if !slices.Equal(got, want) {
		t.Errorf("routes =\n%v\nwant\n%v", got, want)
	}
}

// powershell answers query as JSON, with the property names of its objects,
// which Windows does not translate.
func powershell(t *testing.T, into any, query string) {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), "powershell", "-NoProfile", "-Command",
		"ConvertTo-Json -Depth 3 -InputObject @("+query+")").Output()
	if err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	if err = json.Unmarshal(out, into); err != nil {
		t.Fatalf("%s: %v\n%s", query, err, out)
	}
}

func names(adapters []Adapter) map[string]Adapter {
	byName := make(map[string]Adapter)
	for _, a := range adapters {
		byName[a.Name] = a
	}
	return byName
}

// The adapters of this computer, compared with what PowerShell says of them.
func TestDNSAgreesWithPowerShell(t *testing.T) {
	adapters, err := Adapters()
	if err != nil {
		t.Fatal(err)
	}
	var servers []struct {
		InterfaceAlias  string
		ServerAddresses []string
	}
	powershell(
		t,
		&servers,
		"Get-DnsClientServerAddress -AddressFamily IPv4 | Select-Object InterfaceAlias,ServerAddresses",
	)
	compared := 0
	for _, s := range servers {
		a := names(adapters)[s.InterfaceAlias]
		if !a.Up {
			continue
		}
		v4 := addrs(slices.DeleteFunc(slices.Clone(a.DNS), netip.Addr.Is6))
		if !slices.Equal(v4, s.ServerAddresses) {
			t.Errorf("%s: DNS = %v, PowerShell says %v", a.Name, v4, s.ServerAddresses)
		}
		compared += len(v4)
	}
	if compared == 0 {
		t.Error("no DNS server was compared")
	}
}

func TestDHCPAgreesWithPowerShell(t *testing.T) {
	adapters, err := Adapters()
	if err != nil {
		t.Fatal(err)
	}
	var settings []struct {
		InterfaceAlias string
		Dhcp           int
	}
	powershell(t, &settings, "Get-NetIPInterface -AddressFamily IPv4 | "+
		"Select-Object InterfaceAlias,@{n='Dhcp';e={[int]$_.Dhcp}}")
	byDHCP := 0
	for _, s := range settings {
		a, ok := names(adapters)[s.InterfaceAlias]
		if ok && a.DHCP != (s.Dhcp == 1) {
			t.Errorf("%s: DHCP = %v, PowerShell says %d", a.Name, a.DHCP, s.Dhcp)
		}
		byDHCP += s.Dhcp
	}
	if byDHCP == 0 {
		t.Error("no adapter with DHCP was compared")
	}
}

func TestRoutesAgreeWithPowerShell(t *testing.T) {
	routes, err := Routes()
	if err != nil {
		t.Fatal(err)
	}
	var want []struct{ InterfaceAlias, NextHop string }
	powershell(t, &want, "Get-NetRoute -DestinationPrefix 0.0.0.0/0 | "+
		"Sort-Object { $_.RouteMetric + $_.InterfaceMetric } | Select-Object InterfaceAlias,NextHop")
	at := slices.IndexFunc(routes, func(r Route) bool { return r.Destination.String() == "0.0.0.0/0" })
	if len(want) == 0 || at < 0 {
		t.Fatalf("PowerShell has %d default routes, the table has one at %d", len(want), at)
	}
	if got := routes[at]; got.Gateway.String() != want[0].NextHop || got.Interface != want[0].InterfaceAlias {
		t.Errorf("default route = %+v, PowerShell says %+v", got, want[0])
	}
}

func TestLeaseIsThatOfTheAdapter(t *testing.T) {
	t.Parallel()
	const obtained, expires = 1_800_000_000, 1_800_003_600
	mine := &syscall.IpAdapterInfo{Index: 7, DhcpEnabled: 1, LeaseObtained: obtained, LeaseExpires: expires}
	first := &syscall.IpAdapterInfo{Index: 5, DhcpEnabled: 1, LeaseObtained: 1, LeaseExpires: 2, Next: mine}
	if from, to := leaseOf(first, mine.Index); from.Unix() != obtained || to.Unix() != expires {
		t.Errorf("lease = %v to %v", from, to)
	}
	mine.LeaseExpires = obtained - 1
	if from, to := leaseOf(first, mine.Index); to.Sub(from) != (1<<32-1)*time.Second {
		t.Errorf("a lease without an end = %v to %v", from, to)
	}
	mine.DhcpEnabled = 0
	if from, to := leaseOf(first, mine.Index); !from.IsZero() || !to.IsZero() {
		t.Errorf("a lease without DHCP: %v to %v", from, to)
	}
}
