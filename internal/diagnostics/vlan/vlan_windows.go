//go:build windows

package vlan

import (
	"fmt"

	"github.com/MustardSeedNetworks/seed/internal/logging"
	"github.com/MustardSeedNetworks/seed/internal/platform/winnet"
)

// detectVlanSubinterfacesPlatform reads the VLAN that the adapter's driver tags
// its traffic with. Windows has no subinterfaces, so there is one at most. nil
// means that the driver does not say.
func detectVlanSubinterfacesPlatform(iface string) []int {
	adapter, err := winnet.AdapterByName(iface)
	if err != nil {
		logging.GetLogger().Debug("The adapter's VLAN could not be read", "interface", iface, "error", err)
		return nil
	}
	id, err := adapter.VLAN()
	if err != nil {
		logging.GetLogger().Debug("The adapter's VLAN could not be read", "interface", iface, "error", err)
		return nil
	}
	if id == 0 {
		return []int{}
	}
	return []int{id}
}

// createSupportedPlatform reports that Windows cannot create VLAN
// subinterfaces. Consumer NICs do not expose VLAN configuration to the OS, and
// enterprise NICs use vendor tools rather than any Windows API.
func createSupportedPlatform() bool { return false }

// createVlanInterfacePlatform creates a VLAN interface on Windows.
// This is not supported through standard Windows APIs for most NICs.
func createVlanInterfacePlatform(parentIface string, vlanID int) error {
	return fmt.Errorf("%w: VLAN creation on Windows requires vendor-specific tools (Intel PROSet, Broadcom BACS) "+
		"or Hyper-V virtual switch configuration via PowerShell. "+
		"Standard Windows APIs do not support VLAN interface creation for interface %s with VLAN ID %d. "+
		"See HARDWARE.md for platform-specific VLAN requirements", ErrUnsupported, parentIface, vlanID)
}

// deleteVlanInterfacePlatform deletes a VLAN interface on Windows.
// This is not supported through standard Windows APIs for most NICs.
func deleteVlanInterfacePlatform(parentIface string, vlanID int) error {
	return fmt.Errorf("%w: VLAN deletion on Windows requires vendor-specific tools (Intel PROSet, Broadcom BACS) "+
		"or Hyper-V virtual switch configuration via PowerShell. "+
		"Standard Windows APIs do not support VLAN interface deletion for interface %s with VLAN ID %d. "+
		"See HARDWARE.md for platform-specific VLAN requirements", ErrUnsupported, parentIface, vlanID)
}
