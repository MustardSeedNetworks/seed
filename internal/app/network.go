package app

import (
	"errors"
	"fmt"
	"net/netip"

	"github.com/MustardSeedNetworks/seed/internal/netif"
	"github.com/MustardSeedNetworks/seed/internal/network/ipconfig"
)

// NewNetworkIP builds the IP-config + MTU use-case (ADR-0020), assembling the
// ipconfig port over the netif manager. The manager is resolved through mgr on
// each call so a later-set manager (the api test harness) is honored.
func NewNetworkIP(mgr func() *netif.Manager) *ipconfig.Service {
	return ipconfig.NewService(networkHardware{mgr: mgr})
}

// networkHardware implements ipconfig.Hardware over the netif manager. The
// manager is resolved lazily so a later-set manager (tests) is honored.
type networkHardware struct {
	mgr func() *netif.Manager
}

func (a networkHardware) Settings(iface string) (ipconfig.Settings, error) {
	now, err := a.mgr().Settings(iface)
	if err != nil {
		return ipconfig.Settings{}, outcomeOf(err)
	}
	return ipconfig.Settings{
		Mode:     string(now.Mode),
		StaticIP: ipconfig.StaticIP(now.StaticIPConfig),
		NoDHCP:   outcomeOf(now.NoDHCP),
		NoStatic: outcomeOf(now.NoStatic),
		Seeds:    now.Seeds,
	}, nil
}

func (a networkHardware) ConfigureStaticIP(iface string, ip ipconfig.StaticIP) error {
	err := a.mgr().ConfigureStaticIP(iface, &netif.StaticIPConfig{
		Address: ip.Address,
		Netmask: ip.Netmask,
		Gateway: ip.Gateway,
		DNS:     ip.DNS,
	})
	// The driver's "you asked for something that cannot work" becomes the
	// domain's. Translating here keeps ipconfig free of netif, which is the
	// point of the port.
	if errors.Is(err, netif.ErrInvalidConfig) {
		return fmt.Errorf("%w: %w", ipconfig.ErrInvalidConfig, err)
	}

	return outcomeOf(err)
}

func (a networkHardware) ConfigureDHCP(iface string) error {
	return outcomeOf(a.mgr().ConfigureDHCP(iface))
}

func (a networkHardware) Keep(iface string, address netip.Prefix) error {
	return outcomeOf(a.mgr().Keep(iface, address))
}

func (a networkHardware) EndTrial(iface string) error {
	return outcomeOf(a.mgr().EndTrial(iface))
}

func (a networkHardware) Reset(iface string) error { return outcomeOf(a.mgr().Reset(iface)) }

// outcomeOf translates what the driver says became of the interface.
func outcomeOf(err error) error {
	if unread, ok := errors.AsType[*netif.UnreadableError](err); ok {
		return &ipconfig.UnreadableError{Cause: unread.Cause}
	}
	if errors.Is(err, netif.ErrAddressInUse) {
		err = fmt.Errorf("%w: %w", ipconfig.ErrAddressInUse, err)
	}
	switch {
	// First, because it can carry the reason why putting back failed.
	case errors.Is(err, netif.ErrNotPutBack):
		return fmt.Errorf("%w: %w", ipconfig.ErrNotPutBack, err)
	case errors.Is(err, netif.ErrNoLink):
		return fmt.Errorf("%w: %w", ipconfig.ErrNoLink, err)
	case errors.Is(err, netif.ErrNotPossible):
		return fmt.Errorf("%w: %w", ipconfig.ErrNotPossible, err)
	case errors.Is(err, netif.ErrPutBack):
		return fmt.Errorf("%w: %w", ipconfig.ErrPutBack, err)
	}
	return err
}

func (a networkHardware) SetMTU(iface string, mtu int) error {
	return a.mgr().SetMTU(iface, mtu)
}
func (a networkHardware) RefreshInterfaces() error { return a.mgr().RefreshInterfaces() }
