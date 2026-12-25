//go:build linux

package netif

import (
	"context"
	"fmt"
	"slices"

	"github.com/vishvananda/netlink"

	"github.com/MustardSeedNetworks/seed/internal/validation"
)

// netmaskToCIDR converts a dotted decimal netmask to CIDR prefix length.
func netmaskToCIDR(netmask string) (int, error) {
	prefix, ok := parseNetmask(netmask)
	if !ok {
		return 0, fmt.Errorf("invalid netmask: %s", netmask)
	}
	return prefix, nil
}

// configureStaticIPPlatform has the interface's manager set the address, and
// waits until it is there.
func configureStaticIPPlatform(iface string, cfg *StaticIPConfig) error {
	manager, err := managerOf(iface)
	if err != nil {
		return err
	}
	if err = refusal(manager.MaySetFixed(context.Background())); err != nil {
		return err
	}
	fixed, err := fixedFrom(cfg)
	if err != nil {
		return err
	}
	if used, usedErr := inUse(iface, fixed.Addresses[0].Addr()); usedErr != nil {
		return usedErr
	} else if used {
		return fmt.Errorf("%w: %w", ErrNotPossible, ErrAddressInUse)
	}
	if fixed.Gateway.IsValid() {
		if fixed.Metric, err = metricFor(iface); err != nil {
			return err
		}
	}
	if err = manager.SetFixed(context.Background(), fixed); err != nil {
		return err
	}
	return waitFor(iface, fixedTimeout, func(now systemSettings) bool {
		if fixed.DNS == nil {
			now.dns = nil
		}
		return settingsOf(fixed).isBack(now)
	})
}

// metricFor puts a new default route after those of the other interfaces, which
// stay in use. It is nil, for the manager to go on as it does, where the
// interface has a default route or no other has one.
func metricFor(iface string) (*int, error) {
	link, err := netlink.LinkByName(iface)
	if err != nil {
		return nil, err
	}
	all, err := defaultRoutes(nil)
	if err != nil {
		return nil, err
	}
	return metricAmong(all, link.Attrs().Index), nil
}

func metricAmong(routes []netlink.Route, index int) *int {
	if len(routes) == 0 || slices.ContainsFunc(routes, func(r netlink.Route) bool { return r.LinkIndex == index }) {
		return nil
	}
	after := slices.MaxFunc(routes, func(a, b netlink.Route) int { return a.Priority - b.Priority }).Priority + 1
	return &after
}

// configureDHCPPlatform has the interface's manager switch it to DHCP, and waits
// for the address. An interface on DHCP is left alone: setting it up again would
// lose its address where the server does not answer.
func configureDHCPPlatform(iface string) error {
	manager, err := managerOf(iface)
	if err != nil {
		return err
	}
	if err = refusal(manager.MayUseDHCP(context.Background())); err != nil {
		return err
	}
	now, err := readSettings(iface, manager)
	if err != nil || now.onDHCP() {
		return err
	}
	if err = manager.UseDHCP(context.Background()); err != nil {
		return err
	}
	return waitFor(iface, settleTimeout, systemSettings.onDHCP)
}

// setMTUPlatform sets the MTU on Linux using netlink.
func setMTUPlatform(iface string, mtu int) error {
	// Validate interface name
	if err := validation.ValidateInterface(iface); err != nil {
		return fmt.Errorf("invalid interface: %w", err)
	}

	// Get the link
	link, err := netlink.LinkByName(iface)
	if err != nil {
		return fmt.Errorf("interface not found: %w", err)
	}

	// Set the MTU
	if setErr := netlink.LinkSetMTU(link, mtu); setErr != nil {
		return fmt.Errorf("failed to set MTU: %w", setErr)
	}

	return nil
}
