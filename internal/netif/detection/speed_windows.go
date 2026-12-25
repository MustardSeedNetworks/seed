//go:build windows

package detection

import (
	"math"
	"slices"
	"strings"

	"github.com/MustardSeedNetworks/seed/internal/platform/winnet"
)

// getInterfaceSpeed returns the interface speed in bits per second, zero when
// Windows does not know it.
func getInterfaceSpeed(_ commandRunner, name string) int64 {
	adapter, err := winnet.AdapterByName(name)
	if err != nil || adapter.LinkSpeed > math.MaxInt64 {
		return 0
	}
	return int64(adapter.LinkSpeed)
}

// identifyByPlatformUncached identifies the chipset by what the driver calls
// the adapter, such as "Intel(R) Ethernet Controller I225-V".
func (db *ChipsetDatabase) identifyByPlatformUncached(name string) *ChipsetInfo {
	adapter, err := winnet.AdapterByName(name)
	if err != nil {
		return nil
	}
	return db.IdentifyByKeyword(adapter.Description)
}

// hasTDRCapability checks if the interface supports Time Domain Reflectometry.
// It is a guess from the adapter's description: Windows does not say, and the
// test itself needs the vendor's software.
func hasTDRCapability(name string) bool {
	return describedAs(name, "intel", "broadcom", "marvell", "i210", "i211", "i225", "i350", "bcm57", "tg3")
}

// hasDOMCapability checks if the interface supports Digital Optical Monitoring,
// a guess as in hasTDRCapability.
func hasDOMCapability(name string) bool {
	return describedAs(name, "sfp",
		"10gbe", "10 gbe", "10gbit", "25gbe", "25 gbe", "40gbe", "40 gbe", "100gbe", "100 gbe",
		"mellanox", "connectx", "intel x520", "intel x540", "intel x550", "intel x710", "ixgbe", "i40e")
}

func describedAs(name string, words ...string) bool {
	adapter, err := winnet.AdapterByName(name)
	if err != nil {
		return false
	}
	description := strings.ToLower(adapter.Description)
	return slices.ContainsFunc(words, func(word string) bool { return strings.Contains(description, word) })
}
