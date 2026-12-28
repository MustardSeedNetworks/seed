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

// DefSharedAddress is the catalog key of several devices offering as one known
// DHCP server that is listed without a hardware address.
const DefSharedAddress = "wired-dhcp-server-several-devices"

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
			"names each server's address and hardware address. A device that offers as a " +
			"known server without having its hardware address counts too.",
		Impact: "A client takes the first offer it hears, so any client on this segment can " +
			"get its address, gateway and DNS from the rogue server: it loses the network, " +
			"or its traffic goes through a device nobody approved.",
		Recommendation: "Search the Network Discovery list on the Security page for each " +
			"server in the finding by its address or hardware address, and trace it to " +
			"its switch port from the switch's MAC address table. Turn off DHCP on it: a " +
			"home router or a virtual machine host with its DHCP service on is the usual " +
			"cause. If it is a server you run, add it to the known DHCP servers under " +
			"Settings > Network & Discovery. Clears when no listed server has " +
			"offered for the detector's quiet window.",
	}, {
		ID:                DefSharedAddress,
		RaisesAlert:       true,
		AlertsAtEveryTier: true,
		Category:          anomaly.CategorySecurity,
		DefaultSeverity:   anomaly.SeverityWarning,
		Standards:         []string{"RFC 2131 DHCPOFFER", "RFC 2132 option 54 server identifier"},
		Title:             "Several devices offer as one DHCP server",
		Description: "Offers with the address of a known DHCP server came from more than one " +
			"hardware address, and the list of known servers names no hardware address for it. " +
			"Redundant routers that both pass on DHCP cause this on a healthy network. A " +
			"foreign device that takes the server's address causes it too.",
		Impact: "Seed cannot tell which of the devices is yours. If one is not, clients can " +
			"get their gateway and DNS from it.",
		Recommendation: "Compare the hardware addresses in the finding with your DHCP server " +
			"and your routers. Then say under Settings > Network & Discovery which of them are " +
			"yours: from then on, an offer from any other device is reported as a rogue server. " +
			"Clears once that is saved, or when only one of them has offered for the " +
			"detector's quiet window.",
	}}
}
