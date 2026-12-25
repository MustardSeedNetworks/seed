//go:build linux

package dhcp

import (
	"context"
	"errors"
	"fmt"

	"github.com/MustardSeedNetworks/seed/internal/platform/linuxnet"
)

// renewLeasePlatform has the network manager that runs the interface renew its
// lease. Where neither systemd-networkd nor NetworkManager does, it is refused:
// a DHCP client started by Seed would be a second one, or need root.
func renewLeasePlatform(ctx context.Context, interfaceName string) error {
	link, err := linuxnet.Of(ctx, interfaceName)
	if err == nil {
		err = link.Renew(ctx)
	}
	switch {
	case errors.Is(err, linuxnet.ErrUnmanaged):
		return fmt.Errorf("%w: %w", ErrRenewUnsupported, err)
	case errors.Is(err, linuxnet.ErrNotAllowed):
		return fmt.Errorf("%w: %w", ErrRenewNotAllowed, err)
	case errors.Is(err, linuxnet.ErrNoLease):
		return fmt.Errorf("%w: %w", ErrNoLease, err)
	}
	return err
}
