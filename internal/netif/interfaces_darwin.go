//go:build darwin

package netif

// macOS-specific interface configuration module uses networksetup command-line tool
// for interface configuration, static IP assignment, DHCP management, and DNS setup.

import (
	"context"
	"fmt"
	"net"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/platform/procrun"
)

// Command timeout constants for macOS system utilities.
const (
	// networksetupTimeoutSeconds is the timeout for networksetup commands (static IP, DHCP).
	// 30 seconds allows for slow network reconfiguration operations.
	networksetupTimeoutSeconds = 30

	// ifconfigTimeoutSeconds is the timeout for ifconfig commands (MTU, service lookup).
	// 10 seconds is sufficient for quick interface queries.
	ifconfigTimeoutSeconds = 10
)

// canSetDNS has nothing to ask here: see interfaces_linux.go.
func canSetDNS([]string) error { return nil }

// configureStaticIPPlatform applies static IP on macOS using networksetup.
func configureStaticIPPlatform(iface string, cfg *StaticIPConfig) error {
	// Get the network service name for the interface
	service, err := getNetworkServiceName(iface)
	if err != nil {
		return err
	}

	// Convert CIDR to dotted netmask if needed
	netmask := cfg.Netmask
	if net.ParseIP(netmask) == nil {
		// It's a CIDR prefix, convert to dotted
		var prefix int
		if _, scanErr := fmt.Sscanf(netmask, "%d", &prefix); scanErr != nil {
			return fmt.Errorf("invalid netmask prefix %q: %w", netmask, scanErr)
		}
		netmask = cidrToNetmask(prefix)
	}

	before, err := readSettings(iface, service)
	if err != nil {
		return err
	}
	for _, args := range manualArgs(service, cfg.Address, netmask, cfg.Gateway) {
		if err = networksetup(args...); err != nil {
			return fmt.Errorf("failed to set static IP: %w", err)
		}
	}
	want := macSettings{
		Method: methodManual, ClientID: before.ClientID,
		Addresses: []string{cfg.Address}, Masks: []string{netmask},
		Router: cfg.Gateway, DNS: before.DNS,
	}
	if len(cfg.DNS) > 0 {
		if err = networksetup(dnsArgs(service, cfg.DNS)...); err != nil {
			return fmt.Errorf("failed to configure DNS: %w", err)
		}
		want.DNS = cfg.DNS
	}
	return confirmSettings(iface, service, want)
}

// configureDHCPPlatform switches to DHCP on macOS, the DNS servers with it.
func configureDHCPPlatform(iface string) error {
	service, err := getNetworkServiceName(iface)
	if err != nil {
		return err
	}
	before, err := readSettings(iface, service)
	if err != nil {
		return err
	}
	if err = networksetup("-setdhcp", service); err != nil {
		return err
	}
	if err = networksetup(dnsArgs(service, nil)...); err != nil {
		return fmt.Errorf("failed to take the DNS servers from DHCP: %w", err)
	}
	return confirmSettings(iface, service, macSettings{Method: methodDHCP, ClientID: before.ClientID})
}

func networksetup(args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), networksetupTimeoutSeconds*time.Second)
	defer cancel()
	if err := procrun.Run(exec.CommandContext(ctx, "networksetup", args...)); err != nil {
		return fmt.Errorf("networksetup %s: %w", args[0], err)
	}
	return nil
}

// getNetworkServiceName gets the macOS network service name for an interface.
// Without one there is nothing to change.
//
// Always queries `networksetup -listnetworkserviceorder` rather than relying on
// hardcoded en0/en1 → service-name mappings: on Mac hardware en0 is sometimes
// Wi-Fi (laptops without Ethernet) and en1 is sometimes a USB Ethernet adapter,
// so any static mapping is wrong on some machines (#572).
func getNetworkServiceName(iface string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), ifconfigTimeoutSeconds*time.Second)
	defer cancel()
	output, err := procrun.Output(exec.CommandContext(ctx, "networksetup", "-listnetworkserviceorder"))
	if err != nil {
		return "", fmt.Errorf("%w: failed to list network services: %w", ErrNotPossible, err)
	}
	service, ok := serviceOf(string(output), iface)
	if !ok {
		return "", fmt.Errorf("%w: network service not found for interface %s", ErrNotPossible, iface)
	}
	return service, nil
}

// serviceOf finds the service of exactly iface. The listing has two lines for
// each: "(1) Name" and "(Hardware Port: Ethernet, Device: en10)". A VPN has no
// device.
func serviceOf(listing, iface string) (string, bool) {
	if iface == "" {
		return "", false
	}
	lines := strings.Split(listing, "\n")
	for i, line := range lines {
		if i > 0 && strings.HasSuffix(strings.TrimSpace(line), ", Device: "+iface+")") {
			_, name, found := strings.Cut(lines[i-1], ") ")
			return strings.TrimSpace(name), found
		}
	}
	return "", false
}

// setMTUPlatform sets the MTU on macOS using ifconfig.
func setMTUPlatform(iface string, mtu int) error {
	// Validate interface name exists
	_, err := net.InterfaceByName(iface)
	if err != nil {
		return fmt.Errorf("interface not found: %w", err)
	}

	// Use ifconfig to set MTU
	ctx, cancel := context.WithTimeout(context.Background(), ifconfigTimeoutSeconds*time.Second)
	defer cancel()
	if runErr := procrun.Run(exec.CommandContext(ctx, "ifconfig", iface, "mtu", strconv.Itoa(mtu))); runErr != nil {
		return fmt.Errorf("failed to set MTU: %w", runErr)
	}

	return nil
}
