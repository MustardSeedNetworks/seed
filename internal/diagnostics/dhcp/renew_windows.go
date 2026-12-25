//go:build windows

package dhcp

import (
	"context"

	"github.com/MustardSeedNetworks/seed/internal/platform/winnet"
)

// renewSupportedPlatform reports Windows support.
func renewSupportedPlatform() bool { return true }

// renewLeasePlatform asks the DHCP server again through Windows' DHCP client.
func renewLeasePlatform(ctx context.Context, interfaceName string) error {
	adapter, err := winnet.AdapterByName(interfaceName)
	if err != nil {
		return err
	}
	return adapter.Renew(ctx)
}
