// SPDX-License-Identifier: BUSL-1.1

package netif

// Mode is how an interface gets its IPv4 address.
type Mode string

// ModeOther is one that Seed does not set, such as IPv4 turned off, or an
// interface whose mode the system does not tell.
const (
	ModeDHCP   Mode = "dhcp"
	ModeStatic Mode = "static"
	ModeOther  Mode = ""
)

// Settings are what an interface is set to, whoever set it. Of several fixed
// addresses it holds the first.
type Settings struct {
	StaticIPConfig

	Mode Mode
	// NoDHCP and NoStatic say why Seed cannot set the interface to DHCP or to a
	// fixed address, as far as the system tells before a change.
	NoDHCP, NoStatic error
}

// Settings reads what an interface is set to. It changes nothing.
func (m *Manager) Settings(iface string) (Settings, error) {
	_, snapshotter, err := m.accessTo(iface)
	if err != nil {
		return Settings{}, err
	}
	return snapshotter.Settings(iface)
}

// Settings calls the platform implementation.
func (p platformApplier) Settings(string) (Settings, error) {
	return settingsPlatform(p.to)
}
