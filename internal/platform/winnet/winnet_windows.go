// SPDX-License-Identifier: BUSL-1.1

//go:build windows

package winnet

import (
	"cmp"
	"errors"
	"fmt"
	"net/netip"
	"runtime"
	"slices"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// ErrNoAdapter is an adapter name that Windows does not know.
var ErrNoAdapter = errors.New("no such network adapter")

const (
	// adapterBufferSize is what Microsoft recommends to start with.
	adapterBufferSize = 15 * 1024
	// readAttempts covers adapters that appear between the two calls that ask
	// for the size and for the data.
	readAttempts = 4
	wordSize     = 8
	// flagDHCPv4 is IP_ADAPTER_DHCP_ENABLED.
	flagDHCPv4 = 0x4
)

// Kind is the sort of an adapter that has hardware of its own.
type Kind int

// Other is also an adapter without hardware, such as one of Hyper-V or a VPN.
const (
	Other Kind = iota
	Ethernet
	WiFi
)

// Adapter is one network adapter with its settings.
type Adapter struct {
	// Name is the name net.Interface has, such as "Ethernet 2".
	Name string
	// GUID, in braces and capitals, stays when the adapter gets another name.
	GUID string
	// Description is what the driver calls it.
	Description string
	// Kind is what sort of hardware it is.
	Kind Kind
	// LinkSpeed is in bits per second, the largest number when unknown.
	LinkSpeed uint64
	// Index is the interface index of IPv4, zero on an adapter without IPv4.
	Index uint32
	// Up reports whether the adapter can pass traffic.
	Up bool
	// DHCP reports whether IPv4 is configured by DHCP.
	DHCP bool
	// DHCPServer gave the present lease; the zero Addr without one.
	DHCPServer netip.Addr
	// IPv4 are its IPv4 addresses, those from DHCP first, and FixedIPv4 the ones
	// of them that someone set by hand.
	IPv4, FixedIPv4 []netip.Prefix
	// Unchecked are the IPv4 addresses that Windows does not use yet, because it
	// still asks the network for them, and Duplicate the ones that another
	// device has.
	Unchecked, Duplicate []netip.Addr
	// Gateways and DNS are in the order Windows uses them. A link-local address
	// has the adapter's name as its zone.
	Gateways []netip.Addr
	DNS      []netip.Addr

	indexV6            uint32
	metricV4, metricV6 uint32
}

// Route is one row of the routing table.
type Route struct {
	Destination netip.Prefix
	// Gateway is the zero Addr for a destination on the link itself.
	Gateway netip.Addr
	// Interface is the adapter's name.
	Interface string
	// Metric is the route's own, zero when Windows chooses. Windows adds that
	// of the adapter.
	Metric uint32
}

// Adapters reads every adapter.
func Adapters() ([]Adapter, error) {
	const flags = windows.GAA_FLAG_INCLUDE_GATEWAYS |
		windows.GAA_FLAG_SKIP_ANYCAST | windows.GAA_FLAG_SKIP_MULTICAST
	size := uint32(adapterBufferSize)
	for range readAttempts {
		// In words, for the alignment of the structures.
		buffer := make([]uint64, size/wordSize+1)
		first := (*windows.IpAdapterAddresses)(unsafe.Pointer(&buffer[0]))
		err := windows.GetAdaptersAddresses(windows.AF_UNSPEC, flags, 0, first, &size)
		switch {
		case err == nil:
			adapters := adaptersFrom(first)
			runtime.KeepAlive(buffer)
			return adapters, nil
		case errors.Is(err, windows.ERROR_NO_DATA):
			return nil, nil
		case !errors.Is(err, windows.ERROR_BUFFER_OVERFLOW):
			return nil, fmt.Errorf("read the network adapters: %w", err)
		}
	}
	return nil, fmt.Errorf("read the network adapters: %w", windows.ERROR_BUFFER_OVERFLOW)
}

// AdapterByName reads the adapter called name.
func AdapterByName(name string) (Adapter, error) {
	adapters, err := Adapters()
	if err != nil {
		return Adapter{}, err
	}
	for _, a := range adapters {
		if a.Name == name {
			return a, nil
		}
	}
	return Adapter{}, fmt.Errorf("%w: %s", ErrNoAdapter, name)
}

// tcpipInterfaces holds the IPv4 settings of each adapter.
const tcpipInterfaces = `SYSTEM\CurrentControlSet\Services\Tcpip\Parameters\Interfaces\`

// StaticDNS is the IPv4 DNS servers someone set by hand, which is possible with
// an address from DHCP too.
func (a Adapter) StaticDNS() ([]string, error) {
	key, err := a.openSettings()
	if err != nil {
		return nil, err
	}
	defer func() { _ = key.Close() }()
	servers, _, err := key.GetStringValue("NameServer")
	if err != nil && !errors.Is(err, registry.ErrNotExist) {
		return nil, fmt.Errorf("read the DNS setting of %s: %w", a.Name, err)
	}
	return strings.FieldsFunc(servers, func(r rune) bool { return r == ',' || r == ' ' }), nil
}

func (a Adapter) openSettings() (registry.Key, error) {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, tcpipInterfaces+a.GUID, registry.QUERY_VALUE)
	if err != nil {
		return 0, fmt.Errorf("read the settings of %s: %w", a.Name, err)
	}
	return key, nil
}

// Routes reads the routing table, without the routes of adapters that are down.
// The route Windows prefers comes first.
func Routes() ([]Route, error) {
	adapters, err := Adapters()
	if err != nil {
		return nil, err
	}
	var table *windows.MibIpForwardTable2
	if err = windows.GetIpForwardTable2(windows.AF_UNSPEC, &table); err != nil {
		return nil, fmt.Errorf("read the routing table: %w", err)
	}
	defer windows.FreeMibTable(unsafe.Pointer(table))
	return routesFrom(table.Rows(), adapters), nil
}

func adaptersFrom(first *windows.IpAdapterAddresses) []Adapter {
	var adapters []Adapter
	for from := first; from != nil; from = from.Next {
		a := Adapter{
			Name:        windows.UTF16PtrToString(from.FriendlyName),
			GUID:        strings.ToUpper(windows.BytePtrToString(from.AdapterName)),
			Description: windows.UTF16PtrToString(from.Description),
			Kind:        kindOf(from.IfType, from.Luid),
			LinkSpeed:   from.TransmitLinkSpeed,
			Index:       from.IfIndex,
			Up:          from.OperStatus == windows.IfOperStatusUp,
			DHCP:        from.Flags&flagDHCPv4 != 0,
			DHCPServer:  socketAddr(from.Dhcpv4Server, ""),
			indexV6:     from.Ipv6IfIndex,
			metricV4:    from.Ipv4Metric,
			metricV6:    from.Ipv6Metric,
		}
		// Windows gives the broadcast address while no server has answered.
		if a.DHCPServer == netip.AddrFrom4([4]byte{255, 255, 255, 255}) {
			a.DHCPServer = netip.Addr{}
		}
		a.IPv4, a.FixedIPv4 = ipv4Of(from.FirstUnicastAddress)
		a.Unchecked = ipv4In(from.FirstUnicastAddress, windows.IpDadStateTentative)
		a.Duplicate = ipv4In(from.FirstUnicastAddress, windows.IpDadStateDuplicate)
		for gw := from.FirstGatewayAddress; gw != nil; gw = gw.Next {
			if addr := socketAddr(gw.Address, a.Name); addr.IsValid() && !addr.IsUnspecified() {
				a.Gateways = append(a.Gateways, addr)
			}
		}
		for server := from.FirstDnsServerAddress; server != nil; server = server.Next {
			if addr := socketAddr(server.Address, a.Name); addr.IsValid() && !placeholder(addr) {
				a.DNS = append(a.DNS, addr)
			}
		}
		adapters = append(adapters, a)
	}
	return adapters
}

// kindOf goes by Windows' type of the interface: its name is free text, and
// translated.
func kindOf(ifType uint32, luid uint64) Kind {
	row := windows.MibIfRow2{InterfaceLuid: luid}
	if err := windows.GetIfEntry2Ex(windows.MibIfEntryNormalWithoutStatistics, &row); err != nil {
		return Other
	}
	const hardwareInterface = 0x01
	if row.InterfaceAndOperStatusFlags&hardwareInterface == 0 {
		return Other
	}
	switch ifType {
	case windows.IF_TYPE_ETHERNET_CSMACD:
		return Ethernet
	case windows.IF_TYPE_IEEE80211:
		return WiFi
	default:
		return Other
	}
}

func ipv4Of(first *windows.IpAdapterUnicastAddress) ([]netip.Prefix, []netip.Prefix) {
	var fromDHCP, others, fixed []netip.Prefix
	for unicast := first; unicast != nil; unicast = unicast.Next {
		addr := socketAddr(unicast.Address, "")
		if !addr.Is4() {
			continue
		}
		prefix := netip.PrefixFrom(addr, int(unicast.OnLinkPrefixLength))
		if unicast.PrefixOrigin == windows.IpPrefixOriginDhcp {
			fromDHCP = append(fromDHCP, prefix)
		} else {
			others = append(others, prefix)
		}
		if unicast.PrefixOrigin == windows.IpPrefixOriginManual {
			fixed = append(fixed, prefix)
		}
	}
	return append(fromDHCP, others...), fixed
}

// ipv4In lists the IPv4 addresses in one state of duplicate address detection.
func ipv4In(first *windows.IpAdapterUnicastAddress, state int32) []netip.Addr {
	var in []netip.Addr
	for unicast := first; unicast != nil; unicast = unicast.Next {
		if addr := socketAddr(unicast.Address, ""); addr.Is4() && unicast.DadState == state {
			in = append(in, addr)
		}
	}
	return in
}

// placeholder reports the three site-local addresses that Windows lists as DNS
// servers of an adapter to which nobody gave an IPv6 one.
func placeholder(addr netip.Addr) bool {
	return netip.MustParsePrefix("fec0:0:0:ffff::/64").Contains(addr.WithZone(""))
}

func routesFrom(rows []windows.MibIpForwardRow2, adapters []Adapter) []Route {
	type ranked struct {
		Route

		metric uint64
	}
	found := make([]ranked, 0, len(rows))
	for i := range rows {
		row := &rows[i]
		destination := inetAddr(unsafe.Pointer(&row.DestinationPrefix.Prefix), "")
		if !destination.IsValid() {
			continue
		}
		at := slices.IndexFunc(adapters, func(a Adapter) bool {
			if destination.Is4() {
				return a.Index == row.InterfaceIndex
			}
			return a.indexV6 == row.InterfaceIndex
		})
		if at < 0 || !adapters[at].Up {
			continue
		}
		adapter := &adapters[at]
		r := ranked{
			Destination: netip.PrefixFrom(destination, int(row.DestinationPrefix.PrefixLength)),
			Interface:   adapter.Name,
			Metric:      row.Metric,
		}
		if gw := inetAddr(unsafe.Pointer(&row.NextHop), adapter.Name); gw.IsValid() && !gw.IsUnspecified() {
			r.Gateway = gw
		}
		// Windows compares the sum of both metrics.
		r.metric = uint64(row.Metric) + uint64(adapter.metricV6)
		if destination.Is4() {
			r.metric = uint64(row.Metric) + uint64(adapter.metricV4)
		}
		found = append(found, r)
	}
	slices.SortStableFunc(found, func(a, b ranked) int { return cmp.Compare(a.metric, b.metric) })
	routes := make([]Route, len(found))
	for i := range found {
		routes[i] = found[i].Route
	}
	return routes
}

func socketAddr(from windows.SocketAddress, zone string) netip.Addr {
	if from.Sockaddr == nil || from.SockaddrLength < int32(unsafe.Sizeof(windows.RawSockaddrInet4{})) {
		return netip.Addr{}
	}
	return inetAddr(unsafe.Pointer(from.Sockaddr), zone)
}

// inetAddr reads a SOCKADDR_INET. Its family says how long it is. A link-local
// address gets zone, without which it names no host.
func inetAddr(from unsafe.Pointer, zone string) netip.Addr {
	switch *(*uint16)(from) {
	case windows.AF_INET:
		return netip.AddrFrom4((*windows.RawSockaddrInet4)(from).Addr)
	case windows.AF_INET6:
		addr := netip.AddrFrom16((*windows.RawSockaddrInet6)(from).Addr)
		if addr.IsLinkLocalUnicast() {
			return addr.WithZone(zone)
		}
		return addr
	}
	return netip.Addr{}
}
