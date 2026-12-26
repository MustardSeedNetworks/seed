// SPDX-License-Identifier: BUSL-1.1

//go:build windows

package netif

import (
	"errors"
	"fmt"
	"slices"

	"github.com/MustardSeedNetworks/seed/internal/platform/winnet"
)

// errChanging is an adapter whose routes, read after it, no longer fit it, as
// when its link was lost in between.
var errChanging = errors.New("the adapter is changing")

// savedSettings reads the IPv4 settings of an interface from Windows, or answers
// ErrNoLink. Without a link Windows shows DHCP as on whatever was set, and a
// fixed address set then cannot be taken back: it comes into force with the link.
func savedSettings(to target, _ *InterfaceInfo) (*savedConfig, error) {
	adapter, err := currentAdapter(to)
	if err != nil {
		return nil, err
	}
	if !adapter.Up {
		return nil, ErrNoLink
	}
	return readSettings(adapter)
}

func readSettings(adapter winnet.Adapter) (*savedConfig, error) {
	routes, err := winnet.Routes()
	if err != nil {
		return nil, err
	}
	byHand, err := adapter.StaticDNS()
	if err != nil {
		return nil, err
	}
	return settingsOf(adapter, routes, byHand)
}

// settingsOf is what was set on adapter, apart from what DHCP gave it.
func settingsOf(adapter winnet.Adapter, routes []winnet.Route, dnsByHand []string) (*savedConfig, error) {
	saved := &savedConfig{DHCP: adapter.DHCP, DNS: dnsByHand}
	if adapter.DHCP {
		// Not put back, but a restore without them does not count as one.
		saved.MoreAddresses = adapter.FixedIPv4
		return saved, nil
	}
	if len(adapter.FixedIPv4) == 0 {
		return nil, errNothingToRestore
	}
	saved.Address = adapter.FixedIPv4[0].Addr().String()
	saved.Netmask = cidrToNetmask(adapter.FixedIPv4[0].Bits())
	saved.MoreAddresses = adapter.FixedIPv4[1:]
	for _, route := range routes {
		if route.Interface == adapter.Name && route.Gateway.Is4() && route.Destination.Bits() == 0 {
			saved.Gateways = append(saved.Gateways, savedGateway{Addr: route.Gateway, Metric: route.Metric})
		}
	}
	for _, gw := range adapter.Gateways {
		if gw.Is4() && !slices.ContainsFunc(saved.Gateways, func(s savedGateway) bool { return s.Addr == gw }) {
			return nil, errChanging
		}
	}
	return saved, nil
}

// restorePlatform puts saved back. It goes on after a step that failed, since
// the others may still bring the interface back into the network. What Windows
// shows in the end decides whether it worked.
func restorePlatform(to target, saved *savedConfig) error {
	err := errors.Join(restoreSteps(to, saved)...)
	if shown := confirm(to, "the previous settings", hasSettings(saved)); shown != nil {
		return errors.Join(err, shown)
	}
	return nil
}

func restoreSteps(to target, saved *savedConfig) []error {
	name := "name=" + to.index
	var errs []error
	if saved.DHCP {
		// Also when Windows shows DHCP: it may not show the change that failed
		// yet. An error because DHCP is on already changes nothing.
		errs = append(errs, netsh("set", "address", name, "dhcp"))
	} else {
		errs = append(errs, netsh("set", "address", name, "static", saved.Address, saved.Netmask, "none"))
		for _, address := range saved.MoreAddresses {
			errs = append(errs, netsh(
				"add", "address", name, address.Addr().String(), cidrToNetmask(address.Bits())))
		}
		for _, gw := range saved.Gateways {
			errs = append(errs, netsh(
				"add", "address", name, "gateway="+gw.String(), fmt.Sprintf("gwmetric=%d", gw.Metric)))
		}
	}
	switch {
	case len(saved.DNS) > 0:
		errs = append(errs, configureWindowsDNS(to, saved.DNS))
	case saved.DHCP:
		errs = append(errs, dnsFromDHCP(to))
	default:
		errs = append(errs, netsh("set", "dns", name, "static", "none"))
	}
	return errs
}

// hasSettings is the check that the adapter has the settings of saved, and a
// link, see savedSettings, and that Windows is done checking its addresses.
func hasSettings(saved *savedConfig) func(winnet.Adapter) (bool, error) {
	return func(adapter winnet.Adapter) (bool, error) {
		if !adapter.Up || len(adapter.Unchecked) > 0 {
			return false, nil
		}
		now, err := readSettings(adapter)
		if errors.Is(err, errNothingToRestore) || errors.Is(err, errChanging) {
			return false, nil
		}
		return err == nil && sameSettings(saved, now), err
	}
}

// sameSettings goes by the first address and the order of the DNS servers.
// Windows may list the rest in another order.
func sameSettings(a, b *savedConfig) bool {
	return a.DHCP == b.DHCP && a.Address == b.Address && a.Netmask == b.Netmask && slices.Equal(a.DNS, b.DNS) &&
		sameElements(a.MoreAddresses, b.MoreAddresses) && sameElements(a.Gateways, b.Gateways)
}

// systemSettings is empty here: see current_darwin.go.
type systemSettings struct{}

// sameElements compares two lists whose order does not matter.
func sameElements[T comparable](a, b []T) bool {
	return len(a) == len(b) && !slices.ContainsFunc(a, func(e T) bool { return !slices.Contains(b, e) })
}
