//go:build !linux

package radio

import (
	"net/netip"

	"github.com/MustardSeedNetworks/roots/pkg/nl80211"
)

// Supported reports whether Seed can take a Wi-Fi card on this system. Only
// Linux lets it.
const Supported = false

type hostRoutes struct{}

func (hostRoutes) Defaults() ([]defaultRoute, error) { return nil, nl80211.ErrUnsupported }

func (hostRoutes) Via(netip.Addr) (iface, error) { return iface{}, nl80211.ErrUnsupported }

func (hostRoutes) Holds(string, netip.Addr) (bool, error) { return false, nl80211.ErrUnsupported }
