package netif

import (
	"errors"
	"fmt"
	"net/netip"

	"github.com/MustardSeedNetworks/seed/internal/diagnostics/gateway"
)

// Applying a static IP is several independent changes in sequence — address,
// then gateway, then DNS — and the platform implementations return on the first
// error. That leaves the interface half-configured: on a failure at the gateway
// step the box sits on its new address with its old default route, which is
// precisely the "unreachable, needs physical access" case #50 describes.
//
// Capturing the previous configuration first, and putting it back when any step
// fails, removes that. It is not the connectivity-verify-and-auto-revert the
// issue also asks for — that needs a decision about what "reachable" means and
// a timer that survives losing the caller's own connection — but it removes the
// worst case and is testable without touching a real interface.

// savedConfig is what an interface had before a change.
type savedConfig struct {
	StaticIPConfig

	// DHCP reports an address from DHCP, which is restored as such, with the
	// DNS servers that someone set by hand beside it. Only Windows fills
	// this and the next two; System is what macOS or Linux had.
	DHCP bool
	// MoreAddresses are the fixed ones beside the first, or beside DHCP, and
	// Gateways all of them, with their metrics: setting an address on Windows
	// takes them away.
	MoreAddresses []netip.Prefix
	Gateways      []savedGateway

	System systemSettings
}

type savedGateway struct {
	netip.Addr

	Metric uint32
}

// errNothingToRestore is an interface without an IPv4 address that does not wait
// for one from DHCP either: reverting to "no address" would be a change of its
// own rather than a revert.
var errNothingToRestore = errors.New("interface has no IPv4 address")

// ErrNoLink refuses a change of an interface without a link, on Windows. Nothing
// was changed.
var ErrNoLink = errors.New("the interface has no link")

// ErrNotPossible refuses a change that Seed cannot make on this system, or not
// with its rights. Nothing was changed.
var ErrNotPossible = errors.New("not possible on this system")

// ErrAddressInUse is a fixed address that something else on the network has.
// Linux learns it before the change and has ErrNotPossible beside it.
var ErrAddressInUse = errors.New("the address is in use on the network")

// Why Linux refuses a change, each with ErrNotPossible: nothing there undoes a
// change that fails, Seed may not make it, or systemd-networkd goes by its
// files, which Seed does not write.
var (
	ErrNoManager      = fmt.Errorf("%w: no network manager runs the interface", ErrNotPossible)
	ErrNotAllowed     = fmt.Errorf("%w: not allowed", ErrNotPossible)
	ErrFixedBySystem  = fmt.Errorf("%w: the system's configuration does not use DHCP", ErrNotPossible)
	ErrNoFixedAddress = fmt.Errorf("%w: the system does not keep a fixed address", ErrNotPossible)
)

// UnreadableError refuses a change because the present settings could not be
// read, so that a failure could not be undone. Nothing was changed.
type UnreadableError struct{ Cause error }

func (e *UnreadableError) Error() string {
	return "present network settings could not be read: " + e.Cause.Error()
}

func (e *UnreadableError) Unwrap() error { return e.Cause }

// configSnapshotter captures an interface's current configuration, or answers
// errNothingToRestore.
//
// A seam, so the revert path can be exercised against a fake. Reconfiguring a
// live NIC to test a rollback is how a test takes a machine off the network.
type configSnapshotter interface {
	Snapshot(iface string) (*savedConfig, error)
	Settings(iface string) (Settings, error)
}

// configApplier writes configuration to an interface. The production
// implementation is platformApplier; NewMockManager's never touches the host.
type configApplier interface {
	Apply(iface string, cfg *StaticIPConfig) error
	Restore(iface string, saved *savedConfig) error
	DHCP(iface string) error
	SetMTU(iface string, mtu int) error
}

// platformApplier is the production configApplier and configSnapshotter, for the
// one interface it was made for: reading, changing and putting back reach the
// same one.
type platformApplier struct {
	to      target
	manager *Manager
}

// Snapshot captures what a change is about to overwrite.
func (p platformApplier) Snapshot(iface string) (*savedConfig, error) {
	info, err := p.manager.GetInterface(iface)
	if err != nil {
		return nil, err
	}
	return savedSettings(p.to, info)
}

// Apply calls the platform implementation.
func (p platformApplier) Apply(_ string, cfg *StaticIPConfig) error {
	return configureStaticIPPlatform(p.to, cfg)
}

// Restore calls the platform implementation.
func (p platformApplier) Restore(_ string, saved *savedConfig) error {
	return restorePlatform(p.to, saved)
}

// DHCP calls the platform implementation.
func (p platformApplier) DHCP(_ string) error {
	return configureDHCPPlatform(p.to)
}

// SetMTU calls the platform implementation.
func (p platformApplier) SetMTU(_ string, mtu int) error {
	return setMTUPlatform(p.to, mtu)
}

// ErrPutBack and ErrNotPutBack say what became of an interface after a change
// that failed. Without one of them the change never began.
var (
	ErrPutBack    = errors.New("the previous settings are back")
	ErrNotPutBack = errors.New("the interface may have other settings than before")
)

// errBackAnyway is a Restore that failed on the way to the previous settings,
// which were then seen to be there.
var errBackAnyway = errors.New("the settings are there all the same")

// changeOrPutBack makes a change and restores prev, if there is one, when it
// fails.
func changeOrPutBack(applier configApplier, iface string, prev *savedConfig, change func() error) error {
	err := change()
	if err == nil || errors.Is(err, ErrNotPossible) {
		return err
	}
	if prev == nil {
		return fmt.Errorf("%w: %w", ErrNotPutBack, err)
	}
	restoreErr := applier.Restore(iface, prev)
	if errors.Is(restoreErr, errBackAnyway) {
		return fmt.Errorf("%w: %w; putting back: %w", ErrPutBack, err, restoreErr)
	}
	if restoreErr != nil {
		return fmt.Errorf("%w: %w; putting back: %w", ErrNotPutBack, err, restoreErr)
	}
	return fmt.Errorf("%w: %w", ErrPutBack, err)
}

// splitFirstCIDR returns the address and dotted netmask of the first IPv4
// entry, which is the form the platform apply functions expect.
//
// InterfaceInfo.Addresses holds [net.Addr] strings — "192.168.1.10/24" — while
// StaticIPConfig wants the address and a dotted mask separately.
func splitFirstCIDR(addresses []string) (string, string) {
	for _, addr := range addresses {
		prefix, err := netip.ParsePrefix(addr)
		if err != nil || !prefix.Addr().Is4() {
			continue
		}
		return prefix.Addr().String(), cidrToNetmask(prefix.Bits())
	}
	return "", ""
}

// defaultGatewayIn returns the default route through iface, or "" if it has
// none: an interface can legitimately have an address and no default route.
//
// Prefix 0 is what makes this the DEFAULT gateway rather than the first route
// out of the interface that happens to name one — the connected subnet is
// usually listed first, and on Windows it names "On-link" (seed#2765).
func defaultGatewayIn(routes []gateway.RouteInfo, iface string) string {
	for _, route := range routes {
		if route.Interface == iface && route.Prefix == 0 && route.Gateway != "" {
			return route.Gateway
		}
	}
	return ""
}
