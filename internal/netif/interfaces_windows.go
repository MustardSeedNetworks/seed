//go:build windows

package netif

// Windows-specific interface configuration module uses netsh command-line tool and
// Windows IP Helper API for interface configuration, static IP assignment, DHCP management,
// and DNS setup on Windows systems.

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os/exec"
	"slices"
	"strconv"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/platform/winnet"
	"github.com/MustardSeedNetworks/seed/internal/validation"
)

// Command timeout constants for Windows system utilities.
const (
	// netshTimeoutSeconds is the timeout for netsh commands (static IP, DHCP, DNS).
	// 30 seconds allows for slow network reconfiguration operations.
	netshTimeoutSeconds = 30

	// confirmTimeoutSeconds is how long Windows may take to show a change, with
	// the three seconds in which it asks the network for a fixed address.
	confirmTimeoutSeconds = 10
	confirmIntervalMs     = 200

	// firstExtraDNS is netsh's number for the second DNS server.
	firstExtraDNS = 2
)

// target is the interface a change goes to. netsh takes a name or an index in
// the same place, and a name may be a number, so it gets the index only: looked
// up once, it also stays the same adapter when somebody renames one meanwhile.
type target struct {
	name  string
	index string
}

func resolveTarget(iface string) (target, error) {
	if err := validation.ValidateInterface(iface); err != nil {
		return target{}, fmt.Errorf("interface %q: %w", iface, err)
	}
	found, err := net.InterfaceByName(iface)
	if err != nil {
		return target{}, fmt.Errorf("interface %q: %w", iface, err)
	}
	return target{name: iface, index: strconv.Itoa(found.Index)}, nil
}

// configureStaticIPPlatform applies static IP on Windows using netsh.
func configureStaticIPPlatform(to target, cfg *StaticIPConfig) error {
	address, ok := parseIPv4(cfg.Address)
	if !ok {
		return fmt.Errorf("invalid IP address: %s", cfg.Address)
	}

	// Validate gateway if provided
	if cfg.Gateway != "" && !validation.IsValidIPv4(cfg.Gateway) {
		return fmt.Errorf("invalid gateway address: %s", cfg.Gateway)
	}

	// netsh wants dotted decimal, so normalise whichever form was given.
	prefix, ok := parseNetmask(cfg.Netmask)
	if !ok {
		return fmt.Errorf("invalid netmask: %s", cfg.Netmask)
	}
	if err := netsh("set", "address", "name="+to.index, "static",
		cfg.Address, cidrToNetmask(prefix), cmp.Or(cfg.Gateway, "none")); err != nil {
		return fmt.Errorf("failed to set static IP: %w", err)
	}
	if err := confirm(to, "the address", hasAddress(netip.PrefixFrom(address, prefix), cfg.Gateway)); err != nil {
		return err
	}
	if len(cfg.DNS) > 0 {
		if err := configureWindowsDNS(to, cfg.DNS); err != nil {
			return fmt.Errorf("failed to configure DNS: %w", err)
		}
	}
	return nil
}

// netsh runs one command on the IPv4 settings of an interface, such as
// netsh interface ip set address name=12 dhcp.
func netsh(args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), netshTimeoutSeconds*time.Second)
	defer cancel()
	// netsh is a known Windows system binary, args are validated or come from
	// Windows
	if err := exec.CommandContext(ctx, "netsh", append([]string{"interface", "ip"}, args...)...).Run(); err != nil {
		return fmt.Errorf("netsh %s %s: %w", args[0], args[1], err)
	}
	return nil
}

// configureWindowsDNS sets the DNS servers, without netsh asking them first:
// that takes 12 seconds for each one that does not answer.
func configureWindowsDNS(to target, dnsServers []string) error {
	if err := validation.ValidateDNSServers(dnsServers); err != nil {
		return err
	}
	errs := []error{netsh("set", "dns", "name="+to.index, "static", dnsServers[0], "validate=no")}
	for i, server := range dnsServers[1:] {
		errs = append(errs, netsh(
			"add", "dns", "name="+to.index, server, fmt.Sprintf("index=%d", i+firstExtraDNS), "validate=no"))
	}
	if err := errors.Join(errs...); err != nil {
		return err
	}
	return confirm(to, "the DNS servers", hasDNS(dnsServers...))
}

// configureDHCPPlatform switches to DHCP on Windows.
func configureDHCPPlatform(to target) error {
	if err := addressFromDHCP(to); err != nil {
		return err
	}
	return dnsFromDHCP(to)
}

func addressFromDHCP(to target) error {
	adapter, err := currentAdapter(to)
	if err != nil {
		return err
	}
	// netsh fails on an interface that has DHCP already. Windows asks for the
	// address by itself.
	if adapter.DHCP {
		return nil
	}
	if err = netsh("set", "address", "name="+to.index, "dhcp"); err != nil {
		return fmt.Errorf("failed to enable DHCP for IP: %w", err)
	}
	return confirm(to, "DHCP", func(a winnet.Adapter) (bool, error) { return a.DHCP, nil })
}

func dnsFromDHCP(to target) error {
	if err := netsh("set", "dns", "name="+to.index, "dhcp"); err != nil {
		return fmt.Errorf("failed to enable DHCP for DNS: %w", err)
	}
	return confirm(to, "the DNS servers from DHCP", hasDNS())
}

func currentAdapter(to target) (winnet.Adapter, error) {
	adapters, err := winnet.Adapters()
	if err != nil {
		return winnet.Adapter{}, err
	}
	for _, adapter := range adapters {
		if strconv.FormatUint(uint64(adapter.Index), 10) == to.index {
			return adapter, nil
		}
	}
	return winnet.Adapter{}, fmt.Errorf("%w: %s", winnet.ErrNoAdapter, to.name)
}

// confirm reads back from Windows what a change has set. netsh returns before
// Windows shows it.
func confirm(to target, what string, isSet func(winnet.Adapter) (bool, error)) error {
	ctx, cancel := context.WithTimeout(context.Background(), confirmTimeoutSeconds*time.Second)
	defer cancel()
	for {
		adapter, err := currentAdapter(to)
		if err != nil {
			return err
		}
		done, err := isSet(adapter)
		if err != nil || done {
			return err
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("windows did not take over %s for %s", what, to.name)
		case <-time.After(confirmIntervalMs * time.Millisecond):
		}
	}
}

// hasAddress is the check that this is the only fixed address, with this
// gateway or without one, on an adapter with a link, and that Windows found no
// other device with it: see savedSettings.
func hasAddress(address netip.Prefix, gateway string) func(winnet.Adapter) (bool, error) {
	var gateways []string
	if gateway != "" {
		gateways = []string{gateway}
	}
	return func(adapter winnet.Adapter) (bool, error) {
		if slices.Contains(adapter.Duplicate, address.Addr()) {
			return false, ErrAddressInUse
		}
		var now []string
		for _, gw := range adapter.Gateways {
			if gw.Is4() {
				now = append(now, gw.String())
			}
		}
		return adapter.Up && !adapter.DHCP && slices.Equal(adapter.FixedIPv4, []netip.Prefix{address}) &&
			!slices.Contains(adapter.Unchecked, address.Addr()) && slices.Equal(now, gateways), nil
	}
}

// hasDNS is the check that exactly these DNS servers are set by hand.
func hasDNS(servers ...string) func(winnet.Adapter) (bool, error) {
	return func(adapter winnet.Adapter) (bool, error) {
		byHand, err := adapter.StaticDNS()
		return slices.Equal(byHand, servers), err
	}
}

// setMTUPlatform sets the MTU on Windows using netsh.
func setMTUPlatform(to target, mtu int) error {
	ctx, cancel := context.WithTimeout(context.Background(), netshTimeoutSeconds*time.Second)
	defer cancel()

	// Set MTU using netsh
	// Example: netsh interface ipv4 set subinterface interface=12 mtu=1500 store=persistent
	// netsh is a known Windows system binary, args are validated
	if err := exec.CommandContext(ctx, "netsh", "interface", "ipv4", "set", "subinterface",
		"interface="+to.index, fmt.Sprintf("mtu=%d", mtu), "store=persistent").Run(); err != nil {
		return fmt.Errorf("failed to set MTU: %w", err)
	}

	return nil
}
