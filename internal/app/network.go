package app

import (
	"errors"
	"fmt"

	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/netif"
	"github.com/MustardSeedNetworks/seed/internal/network/ipconfig"
)

// NewNetworkIP builds the IP-config + MTU use-case (ADR-0020), assembling the
// ipconfig ports over the netif manager and the live config. The manager is
// resolved through mgr on each call so a later-set manager (the api test
// harness) is honored; cfg/path are fixed for the process lifetime.
func NewNetworkIP(mgr func() *netif.Manager, cfg *config.Config, path string) *ipconfig.Service {
	return ipconfig.NewService(
		networkHardware{mgr: mgr},
		networkConfigStore{cfg: cfg, path: path},
	)
}

// networkHardware implements ipconfig.Hardware over the netif manager. The
// manager is resolved lazily so a later-set manager (tests) is honored.
type networkHardware struct {
	mgr func() *netif.Manager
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

// outcomeOf translates what the driver says became of the interface.
func outcomeOf(err error) error {
	if unread, ok := errors.AsType[*netif.UnreadableError](err); ok {
		return &ipconfig.UnreadableError{Cause: unread.Cause}
	}
	switch {
	// First, because it can carry the reason why putting back failed.
	case errors.Is(err, netif.ErrNotPutBack):
		return fmt.Errorf("%w: %w", ipconfig.ErrNotPutBack, err)
	case errors.Is(err, netif.ErrNoLink):
		return fmt.Errorf("%w: %w", ipconfig.ErrNoLink, err)
	case errors.Is(err, netif.ErrNoManager):
		return fmt.Errorf("%w: %w", ipconfig.ErrNoManager, err)
	case errors.Is(err, netif.ErrNotAllowed):
		return fmt.Errorf("%w: %w", ipconfig.ErrNotAllowed, err)
	case errors.Is(err, netif.ErrNoFixedAddress):
		return fmt.Errorf("%w: %w", ipconfig.ErrNoFixedAddress, err)
	case errors.Is(err, netif.ErrFixedBySystem):
		return fmt.Errorf("%w: %w", ipconfig.ErrFixedBySystem, err)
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

// networkConfigStore implements ipconfig.ConfigStore over the live config,
// owning the lock + on-disk save the port abstracts away.
type networkConfigStore struct {
	cfg  *config.Config
	path string
}

// IPSettings are those made for iface: an address set on another interface is
// not offered for this one.
func (c networkConfigStore) IPSettings(iface string) ipconfig.Settings {
	c.cfg.RLock()
	defer c.cfg.RUnlock()

	if c.cfg.IP.Interface != iface {
		return ipconfig.Settings{Mode: ipconfig.ModeDHCP}
	}

	s := ipconfig.Settings{Mode: c.cfg.IP.Mode}
	if c.cfg.IP.Static != nil {
		s.Address = c.cfg.IP.Static.Address
		s.Netmask = c.cfg.IP.Static.Netmask
		s.Gateway = c.cfg.IP.Static.Gateway
		s.DNS = c.cfg.IP.Static.DNS
	}
	return s
}

func (c networkConfigStore) PersistStatic(iface string, ip ipconfig.StaticIP) error {
	// Lock for the in-memory mutation only; Save acquires its own RLock and so
	// must run unlocked to avoid the historic deadlock (fixes #783).
	c.cfg.Lock()
	c.cfg.IP.Interface = iface
	c.cfg.IP.Mode = ipconfig.ModeStatic
	c.cfg.IP.Static = &config.StaticIP{
		Address: ip.Address,
		Netmask: ip.Netmask,
		Gateway: ip.Gateway,
		DNS:     ip.DNS,
	}
	c.cfg.Unlock()
	return c.cfg.Save(c.path)
}

func (c networkConfigStore) PersistDHCP(iface string) error {
	c.cfg.Lock()
	c.cfg.IP.Interface = iface
	c.cfg.IP.Mode = ipconfig.ModeDHCP
	c.cfg.IP.Static = nil
	c.cfg.Unlock()
	return c.cfg.Save(c.path)
}
