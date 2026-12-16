// Package discoveryanomaly raises the duplicate IP addresses discovery finds
// as anomalies on the shared engine, under source=wired (ADR-0021, ADR-0029).
// The problem detector decides when a conflict starts and ends; [Producer]
// listens to it and opens and resolves the anomaly, whose alert the anomaly
// alert bridge raises.
package discoveryanomaly

import "github.com/MustardSeedNetworks/seed/internal/anomaly"

// DefDuplicateIP is the catalog key of a duplicate IP address.
const DefDuplicateIP = "wired-duplicate-ip"

// Defs returns the discovery anomaly definitions.
func Defs() []anomaly.Def {
	return []anomaly.Def{{
		ID:                DefDuplicateIP,
		RaisesAlert:       true,
		AlertsAtEveryTier: true,
		Category:          anomaly.CategoryNetHealth,
		DefaultSeverity:   anomaly.SeverityCritical,
		Standards:         []string{"RFC 826 ARP", "RFC 5227 IPv4 address conflict detection"},
		Title:             "Duplicate IP address",
		Description: "More than one hardware address answered discovery's ARP probe for one " +
			"IPv4 address, where one owner is expected. The finding names the address, " +
			"how many hardware addresses answered and which.",
		Impact: "Neighbours send traffic for the address to whichever device answered " +
			"last, so each device holding it keeps losing its connections, and a " +
			"duplicated gateway or server address cuts off everyone who uses it.",
		Recommendation: "Search the Network Discovery list on the Security page for each " +
			"hardware address in the finding to find the devices behind it, and decide " +
			"which one should own the address. Give the others a different static " +
			"address, or remove the stale DHCP reservation or the static entry that " +
			"hands it out twice. If one hardware address is unknown, find its switch " +
			"port from the switch's MAC address table before unplugging anything. " +
			"Clears when the next discovery sweep hears one hardware address for the address.",
	}}
}
