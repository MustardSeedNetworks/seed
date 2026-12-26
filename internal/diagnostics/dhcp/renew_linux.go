//go:build linux

package dhcp

import (
	"context"
	"errors"

	"github.com/MustardSeedNetworks/seed/internal/ifaddress"
	"github.com/MustardSeedNetworks/seed/internal/platform/linuxnet"
)

// renewLeasePlatform has the root helper ask the network manager that runs the
// interface. A DHCP client started by Seed would be a second one, or need root.
func renewLeasePlatform(ctx context.Context, interfaceName string) error {
	link, err := linuxnet.Of(ctx, interfaceName)
	switch {
	case errors.Is(err, linuxnet.ErrUnmanaged):
		return ifaddress.ErrNoManager
	case err != nil:
		return err
	case !link.OnLease():
		return ErrNoLease
	}
	_, err = ifaddress.Ask(ctx, ifaddress.Request{Op: ifaddress.Renew, Interface: interfaceName})
	return err
}
