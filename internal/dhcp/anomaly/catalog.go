// Package dhcpanomaly raises the rogue DHCP servers the rogue detector finds
// as anomalies on the shared engine, under source=wired (ADR-0021,
// ADR-0029). The detector decides when a server starts and stops offering;
// [Producer] listens to it and keeps one anomaly per capture interface open
// while any rogue server offers there, whose alert the anomaly alert bridge
// raises.
package dhcpanomaly

import "github.com/MustardSeedNetworks/seed/internal/anomaly"

// DefRogueServer is the catalog key of a rogue DHCP server, including a
// second server answering the same clients.
const DefRogueServer = "wired-rogue-dhcp-server"

// Defs returns the DHCP anomaly definitions.
func Defs() []anomaly.Def {
	return []anomaly.Def{{
		ID:                DefRogueServer,
		RaisesAlert:       true,
		AlertsAtEveryTier: true,
		Category:          anomaly.CategorySecurity,
		DefaultSeverity:   anomaly.SeverityCritical,
		Standards:         []string{"RFC 2131 DHCPOFFER", "RFC 2132 option 54 server identifier"},
		Title:             "Rogue DHCP server",
		Description: "A DHCP server that is not on the known-servers list offered addresses " +
			"on the interface Seed captures on. One offer is enough, and a second server " +
			"answering the same clients as the real one counts the same way. The finding " +
			"names each server's address and hardware address.",
		Impact: "A client takes the first offer it hears, so any client on this segment can " +
			"get its address, gateway and DNS from the rogue server: it loses the network, " +
			"or its traffic goes through a device nobody approved.",
		Recommendation: "Search the Network Discovery list on the Security page for each " +
			"server in the finding by its address or hardware address, and trace it to " +
			"its switch port from the switch's MAC address table. Turn off DHCP on it: a " +
			"home router or a virtual machine host with its DHCP service on is the usual " +
			"cause. If it is a server you run, add its address to the known DHCP servers " +
			"(dhcp.rogue_detection.known_servers). Clears when no listed server has " +
			"offered for the detector's quiet window.",
	}}
}
