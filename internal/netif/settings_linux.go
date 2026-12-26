// SPDX-License-Identifier: BUSL-1.1

//go:build linux

package netif

import (
	"context"
	"errors"

	"github.com/MustardSeedNetworks/seed/internal/ifaddress"
	"github.com/MustardSeedNetworks/seed/internal/platform/linuxnet"
)

// settingsPlatform tells the mode by the addresses that the interface has: DHCP
// with a lease, whatever is beside it, or else a fixed one. Without an address
// the mode stays open.
func settingsPlatform(to target) (Settings, error) {
	manager, err := linuxnet.Of(context.Background(), to)
	if errors.Is(err, linuxnet.ErrUnmanaged) {
		err = outcomeOf(ifaddress.ErrNoManager)
		return Settings{NoDHCP: err, NoStatic: err}, nil
	}
	if err != nil {
		return Settings{}, err
	}
	now, err := readSettings(to, manager)
	if err != nil {
		return Settings{}, err
	}
	settings := now.shown()
	seeds, err := ifaddress.Ask(context.Background(), ifaddress.Request{Op: ifaddress.Status, Interface: to})
	if err != nil {
		err = outcomeOf(err)
		settings.NoDHCP, settings.NoStatic = err, err
		return settings, nil
	}
	settings.NoDHCP, settings.NoStatic = refusalOf(seeds.NoDHCP), refusalOf(seeds.NoStatic)
	settings.Seeds = &seeds
	return settings, nil
}

func refusalOf(code ifaddress.CodeError) error {
	if code == "" {
		return nil
	}
	return outcomeOf(code)
}

func (s systemSettings) shown() Settings {
	if s.lease.IsValid() {
		return Settings{Mode: ModeDHCP}
	}
	var settings Settings
	if fixed := s.fixed(); len(fixed) > 0 {
		settings.Mode = ModeStatic
		settings.Address, settings.Netmask = fixed[0].Addr().String(), cidrToNetmask(fixed[0].Bits())
		if len(s.gateways) > 0 {
			settings.Gateway = s.gateways[0].String()
		}
		for _, server := range s.dns {
			settings.DNS = append(settings.DNS, server.String())
		}
	}
	return settings
}
