// Package discoveryanomaly raises the problems discovery finds on the wire as
// anomalies on the shared engine, under source=wired (ADR-0021, ADR-0029): a
// duplicate IP address, an interface address whose mask disagrees with its
// network, an SNMPv3 device that also answers a community string, and a device
// the operator classed unauthorized or flagged. The problem detector decides
// when each of the first three starts and ends; [Producer] listens to it and
// opens and resolves the anomaly. [Authorizations] does the same for the
// classed devices. The anomaly alert bridge raises their alerts.
package discoveryanomaly

import "github.com/MustardSeedNetworks/seed/internal/anomaly"

// Def IDs are the stable catalog keys of the discovery anomalies.
const (
	DefDuplicateIP        = "wired-duplicate-ip"
	DefBadMask            = "wired-bad-mask"
	DefSNMPv3AnswersV2c   = "wired-snmpv3-answers-v2c"
	DefUnauthorizedDevice = "wired-unauthorized-device"
	DefFlaggedDevice      = "wired-flagged-device"
)

// Defs returns the discovery anomaly definitions.
func Defs() []anomaly.Def {
	return append([]anomaly.Def{{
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
	}, {
		ID:              DefBadMask,
		RaisesAlert:     true,
		Category:        anomaly.CategoryNetHealth,
		DefaultSeverity: anomaly.SeverityWarning,
		Standards:       []string{"RFC 950 subnet masks", "RFC 4632 CIDR"},
		Title:           "Bad subnet mask",
		Description: "An interface address discovery read from a device's IP-MIB has a different " +
			"prefix length than its network uses. The network's mask is the gateway's when " +
			"the seed host's gateway has an address there, otherwise the routers' when they " +
			"agree, otherwise the one at least two neighbouring devices agree on. The finding " +
			"names the address, its mask, the reference mask and where the reference came from.",
		Impact: "With a mask wider than the network's, the device takes addresses beyond " +
			"the subnet for neighbours and ARPs for them instead of using the gateway, so " +
			"its connections to them fail. With a narrower mask it sends some neighbours " +
			"through the gateway or cannot reach them. Users of this device find some " +
			"addresses answer and others time out.",
		Recommendation: "Compare the mask on the interface that holds the address in the " +
			"finding with the reference mask, for example with show ip interface on a " +
			"switch or ip addr on a Linux host. If the address is static, correct the mask " +
			"on that interface; if DHCP hands it out, correct the subnet mask option in its " +
			"scope. When the reference came from neighbours rather than the gateway, check " +
			"the gateway's own mask on that network first. Clears when the next discovery " +
			"sweep reads the reference mask on the address.",
	}, {
		ID:              DefSNMPv3AnswersV2c,
		RaisesAlert:     true,
		Category:        anomaly.CategorySecurity,
		DefaultSeverity: anomaly.SeverityWarning,
		Standards:       []string{"RFC 3414 SNMPv3 USM", "RFC 3584 SNMP coexistence", "RFC 1901 SNMPv2c"},
		Title:           "SNMPv3 device also answers a community string",
		Description: "Discovery reached the device over SNMPv3, then sent one SNMPv2c GET of " +
			"sysObjectID.0 with each community configured in Seed, stopping at the first " +
			"answer, and the device answered. The finding names the device, never the " +
			"community.",
		Impact: "A community string crosses the network in cleartext, so anyone on a path to " +
			"this device can capture it and read the device's configuration and tables, or " +
			"change them if the community allows writes. The authentication and privacy " +
			"configured for SNMPv3 on this device protect nothing while the community works.",
		Recommendation: "On the device in the finding, remove the v1/v2c community and keep " +
			"only the SNMPv3 user Seed polls with: no snmp-server community on Cisco IOS, or " +
			"delete the rocommunity line from snmpd.conf. If another poller still needs the " +
			"community, restrict it with an access list to that poller's address and plan " +
			"its move to SNMPv3. Clears when the next discovery sweep gets no answer from " +
			"the device to any community configured in Seed.",
	}}, authorizationDefs()...)
}

// authorizationDefs are the devices an operator classed, raised by [Authorizations].
func authorizationDefs() []anomaly.Def {
	return []anomaly.Def{{
		ID:              DefUnauthorizedDevice,
		RaisesAlert:     true,
		Category:        anomaly.CategoryAuthorization,
		DefaultSeverity: anomaly.SeverityError,
		Standards:       []string{"CIS Controls v8 1.2 Address Unauthorized Assets"},
		Title:           "Unauthorized device on the network",
		Description: "Discovery heard a device whose hardware address an operator classed " +
			"unauthorized. The finding names the device, its address and vendor, and who " +
			"classed it.",
		Impact: "A device that was ruled out is connected and can reach whatever its network " +
			"reaches. It can scan or attack its neighbours, answer for another device's " +
			"address, or carry data out.",
		Recommendation: "Search the MAC address table of the switches for the hardware address " +
			"in the finding, for example with show mac address-table address on Cisco IOS, to " +
			"find the port it is on. Shut that port or remove the device. If it does belong " +
			"here, class it authorized in the Network Discovery list. Clears when its class " +
			"changes, or once discovery has not heard it for 24 hours.",
	}, {
		ID:              DefFlaggedDevice,
		RaisesAlert:     true,
		Category:        anomaly.CategoryAuthorization,
		DefaultSeverity: anomaly.SeverityWarning,
		Standards:       []string{"CIS Controls v8 1.1 Enterprise Asset Inventory"},
		Title:           "Flagged device on the network",
		Description: "Discovery heard a device whose hardware address an operator flagged to be " +
			"told about when it is present. The finding names the device, its address and " +
			"vendor, and who flagged it.",
		Impact: "Someone marked this device as needing a decision, and it is on the network " +
			"now. Until it is identified, nobody can say whether its traffic and access are " +
			"expected.",
		Recommendation: "Open the device in the Network Discovery list while it is online and " +
			"use its name, vendor, open ports and SNMP details to establish what it is and who " +
			"owns it. Then record the answer: class it authorized or neighbor if it is " +
			"expected, or unauthorized if it is not. Clears when it is no longer flagged, or " +
			"once discovery has not heard it for 24 hours.",
	}}
}
