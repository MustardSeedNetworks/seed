//go:build !linux

package radio

import "github.com/MustardSeedNetworks/roots/pkg/nl80211"

// openHost: only Linux lets Seed take a radio.
func openHost() (host, error) { return nil, nl80211.ErrUnsupported }

func openLinks() (linkHost, error) { return nil, nl80211.ErrUnsupported }

func switchedOff(error) bool { return false }
