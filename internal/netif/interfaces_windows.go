//go:build windows

package netif

// Windows-specific interface configuration module uses netsh command-line tool and
// Windows IP Helper API for interface configuration, static IP assignment, DHCP management,
// and DNS setup on Windows systems.

import (
	"context"
	"fmt"
	"net"
	"os/exec"
	"strconv"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/diagnostics/dhcp"
	"github.com/MustardSeedNetworks/seed/internal/validation"
)

// Command timeout constants for Windows system utilities.
const (
	// netshTimeoutSeconds is the timeout for netsh commands (static IP, DHCP, DNS).
	// 30 seconds allows for slow network reconfiguration operations.
	netshTimeoutSeconds = 30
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
	// Validate IP address
	if !validation.IsValidIPv4(cfg.Address) {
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
	netmask := cidrToNetmask(prefix)

	ctx, cancel := context.WithTimeout(context.Background(), netshTimeoutSeconds*time.Second)
	defer cancel()

	// Set static IP using netsh
	// Example: netsh interface ip set address name=12 static 192.168.1.100 255.255.255.0 192.168.1.1
	args := []string{
		"interface", "ip", "set", "address",
		"name=" + to.index, "static", cfg.Address, netmask,
	}
	if cfg.Gateway != "" {
		args = append(args, cfg.Gateway)
	}

	// netsh is a known Windows system binary, args are validated
	if err := exec.CommandContext(ctx, "netsh", args...).Run(); err != nil {
		return fmt.Errorf("failed to set static IP: %w", err)
	}

	// Configure DNS if provided
	if len(cfg.DNS) > 0 {
		if err := configureWindowsDNS(ctx, to, cfg.DNS); err != nil {
			return fmt.Errorf("failed to configure DNS: %w", err)
		}
	}

	return nil
}

// configureWindowsDNS sets DNS servers on Windows using netsh.
func configureWindowsDNS(ctx context.Context, to target, dnsServers []string) error {
	// Validate DNS servers
	if err := validation.ValidateDNSServers(dnsServers); err != nil {
		return err
	}

	// Set primary DNS
	// Example: netsh interface ip set dns name=12 static 8.8.8.8
	args := []string{
		"interface", "ip", "set", "dns",
		"name=" + to.index, "static", dnsServers[0],
	}

	// netsh is a known Windows system binary, args are validated
	if err := exec.CommandContext(ctx, "netsh", args...).Run(); err != nil {
		return fmt.Errorf("failed to set primary DNS: %w", err)
	}

	// Add additional DNS servers
	for i := 1; i < len(dnsServers); i++ {
		// Example: netsh interface ip add dns name=12 8.8.4.4 index=2
		addArgs := []string{
			"interface", "ip", "add", "dns",
			"name=" + to.index, dnsServers[i], fmt.Sprintf("index=%d", i+1),
		}

		// netsh is a known Windows system binary, args are validated
		if err := exec.CommandContext(ctx, "netsh", addArgs...).Run(); err != nil {
			return fmt.Errorf("failed to add DNS server %s: %w", dnsServers[i], err)
		}
	}

	return nil
}

// configureDHCPPlatform switches to DHCP on Windows.
func configureDHCPPlatform(to target) error {
	ctx, cancel := context.WithTimeout(context.Background(), netshTimeoutSeconds*time.Second)
	defer cancel()

	// Example: netsh interface ip set address name=12 dhcp
	// netsh is a known Windows system binary, args are validated
	if err := exec.CommandContext(ctx, "netsh", "interface", "ip", "set", "address", "name="+to.index, "dhcp").
		Run(); err != nil {
		return fmt.Errorf("failed to enable DHCP for IP: %w", err)
	}

	// Example: netsh interface ip set dns name=12 dhcp
	// netsh is a known Windows system binary, args are validated
	if err := exec.CommandContext(ctx, "netsh", "interface", "ip", "set", "dns", "name="+to.index, "dhcp").
		Run(); err != nil {
		return fmt.Errorf("failed to enable DHCP for DNS: %w", err)
	}

	// The interface is on DHCP now. Asking for a lease at once can fail, for
	// example without a link; Windows then goes on asking.
	_ = dhcp.ReleaseDHCP(to.name)
	_ = dhcp.RenewDHCP(to.name)
	return nil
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
