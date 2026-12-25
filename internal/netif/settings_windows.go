// SPDX-License-Identifier: BUSL-1.1

//go:build windows

package netif

import "errors"

// settingsPlatform reads nothing of an interface without a link: Windows shows
// DHCP as on there, whatever was set.
func settingsPlatform(to target) (Settings, error) {
	saved, err := savedSettings(to, nil)
	switch {
	case errors.Is(err, errNothingToRestore):
		return Settings{}, nil
	case errors.Is(err, ErrNoLink):
		return Settings{NoDHCP: err, NoStatic: err}, nil
	case err != nil:
		return Settings{}, err
	}
	return saved.shown(), nil
}

func (c *savedConfig) shown() Settings {
	if c.DHCP {
		return Settings{Mode: ModeDHCP, DNS: c.DNS}
	}
	settings := Settings{Mode: ModeStatic, StaticIPConfig: c.StaticIPConfig}
	if len(c.Gateways) > 0 {
		settings.Gateway = c.Gateways[0].String()
	}
	return settings
}
