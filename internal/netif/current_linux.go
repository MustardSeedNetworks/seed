// SPDX-License-Identifier: BUSL-1.1

//go:build linux

package netif

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"time"

	"github.com/vishvananda/netlink"

	"github.com/MustardSeedNetworks/seed/internal/platform/linuxnet"
)

const (
	// settleTimeout is how long an interface may take to have its address, which
	// with DHCP is a request and an answer. fixedTimeout is the same for one that
	// its manager only has to set.
	settleTimeout = 30 * time.Second
	fixedTimeout  = 5 * time.Second
	settlePoll    = 250 * time.Millisecond
)

// systemSettings is what an interface had. The DNS servers are those that
// NetworkManager knows.
type systemSettings struct {
	addresses []netip.Prefix
	gateways  []netip.Addr
	lease     netip.Addr     // the one of addresses that came from DHCP, if any
	profile   []netip.Prefix // those that the system's configuration adds to the lease
	dns       []netip.Addr
	metric    *int // what NetworkManager is to use, if savedSettings read it
}

// managerOf returns what runs the interface, if Seed may have it put the
// interface back.
func managerOf(to target) (*linuxnet.Link, error) {
	manager, err := linuxnet.Of(context.Background(), to)
	if err != nil {
		return nil, refusal(err)
	}
	return manager, refusal(manager.MayRestore(context.Background()))
}

// refusal translates the reasons of linuxnet.
func refusal(err error) error {
	switch {
	case errors.Is(err, linuxnet.ErrUnmanaged):
		return fmt.Errorf("%w: %w", ErrNoManager, err)
	case errors.Is(err, linuxnet.ErrNotAllowed):
		return fmt.Errorf("%w: %w", ErrNotAllowed, err)
	case errors.Is(err, linuxnet.ErrNoFixedAddress):
		return fmt.Errorf("%w: %w", ErrNoFixedAddress, err)
	case errors.Is(err, linuxnet.ErrFixedBySystem):
		return fmt.Errorf("%w: %w", ErrFixedBySystem, err)
	}
	return err
}

func savedSettings(to target, _ *InterfaceInfo) (*savedConfig, error) {
	manager, err := managerOf(to)
	if err != nil {
		return nil, err
	}
	now, err := readSettings(to, manager)
	if err != nil {
		return nil, err
	}
	metric, err := manager.Metric(context.Background())
	if err != nil {
		return nil, err
	}
	now.metric = &metric
	return &savedConfig{System: now}, nil
}

func readSettings(to target, manager *linuxnet.Link) (systemSettings, error) {
	now := systemSettings{dns: manager.DNS()}
	link, err := netlink.LinkByName(to)
	if err != nil {
		return now, err
	}
	addresses, err := netlink.AddrList(link, netlink.FAMILY_V4)
	if err != nil {
		return now, err
	}
	for _, address := range addresses {
		ip, ok := netip.AddrFromSlice(address.IP.To4())
		if !ok {
			continue
		}
		ones, _ := address.Mask.Size()
		now.addresses = append(now.addresses, netip.PrefixFrom(ip, ones))
		if ip == manager.Lease() {
			now.lease = ip
		}
	}
	if now.lease.IsValid() {
		if now.profile, err = manager.BesideDHCP(context.Background()); err != nil {
			return now, err
		}
	}
	routes, err := defaultRoutes(link)
	if err != nil {
		return now, err
	}
	for _, route := range routes {
		if gateway, ok := netip.AddrFromSlice(route.Gw.To4()); ok && !slices.Contains(now.gateways, gateway) {
			now.gateways = append(now.gateways, gateway)
		}
	}
	return now, nil
}

// defaultRoutes are those of link, or of every link for nil.
func defaultRoutes(link netlink.Link) ([]netlink.Route, error) {
	routes, err := netlink.RouteList(link, netlink.FAMILY_V4)
	if err != nil {
		return nil, fmt.Errorf("read the routing table: %w", err)
	}
	return slices.DeleteFunc(routes, func(route netlink.Route) bool {
		if route.Dst == nil {
			return false
		}
		ones, _ := route.Dst.Mask.Size()
		return ones != 0
	}), nil
}

// restorePlatform has the manager set the interface up again as its own
// configuration says. Where that is not what was there before, Seed had set it,
// and sets it again.
func restorePlatform(to target, saved *savedConfig) error {
	manager, err := linuxnet.Of(context.Background(), to)
	if err != nil {
		return err
	}
	before := saved.System
	return before.putBack(manager, func(timeout time.Duration) error {
		return waitFor(to, timeout, before.isBack)
	})
}

// setter is the part of a [linuxnet.Link] that putting back needs.
type setter interface {
	Restore(ctx context.Context) error
	UseDHCP(ctx context.Context) error
	SetFixed(ctx context.Context, fixed linuxnet.Fixed) error
}

// putBack reports a manager that failed also where the interface shows its
// settings again, then with errBackAnyway.
func (s systemSettings) putBack(manager setter, shown func(time.Duration) error) error {
	ctx := context.Background()
	err := manager.Restore(ctx)
	timeout := fixedTimeout
	if s.lease.IsValid() {
		timeout = settleTimeout
	}
	notShown := shown(timeout)
	switch {
	case notShown == nil:
		return backAfter(err)
	case s.lease.IsValid():
		notShown = manager.UseDHCP(ctx)
	case len(s.addresses) > 0:
		notShown = manager.SetFixed(ctx, s.asFixed())
	default:
		return errors.Join(err, notShown)
	}
	if notShown == nil {
		notShown = shown(timeout)
	}
	if notShown == nil {
		return backAfter(err)
	}
	return errors.Join(err, notShown)
}

func backAfter(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%w: %w", errBackAnyway, err)
}

// asFixed names the DNS servers also where there were none, so that others go
// away again. Of several default routes it keeps the first.
func (s systemSettings) asFixed() linuxnet.Fixed {
	fixed := linuxnet.Fixed{Addresses: s.addresses, Metric: s.metric, DNS: append([]netip.Addr{}, s.dns...)}
	if len(s.gateways) > 0 {
		fixed.Gateway = s.gateways[0]
	}
	return fixed
}

func settingsOf(fixed linuxnet.Fixed) systemSettings {
	s := systemSettings{addresses: fixed.Addresses, dns: fixed.DNS}
	if fixed.Gateway.IsValid() {
		s.gateways = []netip.Addr{fixed.Gateway}
	}
	return s
}

// isBack compares the interface with what it had. DHCP may give another address
// than before, and with it other gateways and DNS servers. The metric of a
// route is NetworkManager's: it changes with its check for the internet.
func (s systemSettings) isBack(now systemSettings) bool {
	if !sameElements(s.fixed(), now.fixed()) || s.lease.IsValid() && !now.lease.IsValid() {
		return false
	}
	if now.lease.IsValid() {
		return len(s.gateways) == 0 || len(now.gateways) > 0
	}
	return sameElements(s.gateways, now.gateways) && sameElements(s.dns, now.dns)
}

// fixed are the addresses that did not come from DHCP.
func (s systemSettings) fixed() []netip.Prefix {
	return slices.DeleteFunc(slices.Clone(s.addresses), func(p netip.Prefix) bool { return p.Addr() == s.lease })
}

// onDHCP is an address from DHCP, and beside it only those that the system's
// configuration of the interface adds.
func (s systemSettings) onDHCP() bool {
	return s.lease.IsValid() && sameElements(s.fixed(), s.profile)
}

// waitFor reads the interface until it is as wanted.
func waitFor(to target, timeout time.Duration, wanted func(systemSettings) bool) error {
	for deadline := time.Now().Add(timeout); ; time.Sleep(settlePoll) {
		var now systemSettings
		manager, err := linuxnet.Of(context.Background(), to)
		if err == nil {
			now, err = readSettings(to, manager)
		}
		if err == nil && wanted(now) {
			return nil
		}
		if time.Now().After(deadline) {
			return errors.Join(err, fmt.Errorf("%s shows %v after %s", to, now.addresses, timeout))
		}
	}
}

// fixedFrom leaves DNS nil without servers, so that those set by hand stay, as
// on macOS and Windows.
func fixedFrom(cfg *StaticIPConfig) (linuxnet.Fixed, error) {
	var fixed linuxnet.Fixed
	address, ok := parseIPv4(cfg.Address)
	if !ok {
		return fixed, fmt.Errorf("invalid IP address: %s", cfg.Address)
	}
	prefix, err := netmaskToCIDR(cfg.Netmask)
	if err != nil {
		return fixed, err
	}
	fixed.Addresses = []netip.Prefix{netip.PrefixFrom(address, prefix)}
	if cfg.Gateway != "" {
		if fixed.Gateway, ok = parseIPv4(cfg.Gateway); !ok {
			return fixed, fmt.Errorf("invalid gateway: %s", cfg.Gateway)
		}
	}
	for _, server := range cfg.DNS {
		dns, valid := parseIPv4(server)
		if !valid {
			return fixed, fmt.Errorf("invalid DNS server: %s", server)
		}
		fixed.DNS = append(fixed.DNS, dns)
	}
	return fixed, nil
}
