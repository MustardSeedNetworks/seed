// SPDX-License-Identifier: BUSL-1.1

//go:build darwin

package netif

func settingsPlatform(to target) (Settings, error) {
	service, err := getNetworkServiceName(to)
	if err != nil {
		return Settings{}, err
	}
	now, err := readSettings(to, service)
	if err != nil {
		return Settings{}, err
	}
	settings := now.shown()
	if _, err = now.restoreArgs(service); err != nil {
		settings.NoDHCP, settings.NoStatic = err, err
	}
	return settings, nil
}

func (s systemSettings) shown() Settings {
	settings := Settings{DNS: s.DNS}
	switch {
	case s.Method == methodDHCP || s.Method == methodBOOTP:
		settings.Mode = ModeDHCP
	case s.Method == methodManual && len(s.Addresses) > 0 && len(s.Masks) > 0:
		settings.Mode = ModeStatic
		settings.Address, settings.Netmask, settings.Gateway = s.Addresses[0], s.Masks[0], s.Router
	}
	return settings
}
