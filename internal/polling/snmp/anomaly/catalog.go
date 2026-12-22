// Package snmpanomaly is the SNMP anomaly source: it reads what the poller
// collects from each device (interface counters, host resources, spanning tree,
// system uptime) and raises the wired problems a field tester names, as
// detections on the shared anomaly engine under source=snmp (ADR-0021,
// ADR-0029). The rules are pure over the collectors' observations; [Producer]
// stamps the source and persists through the server-owned Coordinator.
//
// The copy follows the problem-catalog text bar: the description says what
// was measured, the evidence carries the measured value and the threshold, the
// impact says who on this network feels it, and the recommendation gives the
// first concrete step, the next one if that is clean, and how to confirm the
// fix.
package snmpanomaly

import (
	"slices"

	"github.com/MustardSeedNetworks/seed/internal/alerts"
	"github.com/MustardSeedNetworks/seed/internal/anomaly"
)

// Def IDs are the stable catalog keys of the SNMP-sourced anomalies.
const (
	DefInterfaceErrors   = "snmp-interface-errors"
	DefFCSErrors         = "snmp-fcs-errors"
	DefPacketDiscards    = "snmp-packet-discards"
	DefHighUtilization   = "snmp-high-utilization"
	DefHalfDuplex        = "snmp-half-duplex"
	DefInterfaceDown     = alerts.RuleInterfaceDown
	DefHighCPU           = "snmp-high-cpu"
	DefHighMemory        = "snmp-high-memory"
	DefHighDisk          = "snmp-high-disk"
	DefDeviceRebooted    = "snmp-device-rebooted"
	DefSTPTopologyChange = "snmp-stp-topology-change"
)

// Defs returns the SNMP anomaly definitions. Every instance raises one alert
// through the anomaly bridge and resolves it when it clears; these are the
// only threshold and text for each condition.
func Defs() []anomaly.Def {
	return slices.Concat(interfaceDefs(), linkDefs(), resourceDefs(), deviceDefs())
}

func interfaceDefs() []anomaly.Def {
	return []anomaly.Def{
		{
			ID:              DefInterfaceErrors,
			RaisesAlert:     true,
			Category:        anomaly.CategoryNetHealth,
			DefaultSeverity: anomaly.SeverityWarning,
			Standards:       []string{"RFC 2863 ifInErrors/ifOutErrors"},
			Title:           "Interface errors over threshold",
			Description: "The port counted receive or transmit errors other than FCS errors " +
				"faster than the threshold between two polls. The finding names the port, " +
				"the rate in each direction and the threshold.",
			Impact: "Frames that hit an error are dropped at this port, so the hosts behind " +
				"it retransmit: file copies stall and voice and video on that link break up.",
			Recommendation: "Open the port on the Interfaces page and see which direction " +
				"is counting. Receive errors with no FCS errors usually mean runts or " +
				"oversized frames: compare the MTU on both ends of the link. Transmit " +
				"errors point at this switch's port or buffer, so move the link to a " +
				"spare port. Fixed when the next two polls count no new errors.",
		},
		{
			ID:              DefFCSErrors,
			RaisesAlert:     true,
			Category:        anomaly.CategoryNetHealth,
			DefaultSeverity: anomaly.SeverityWarning,
			Standards:       []string{"RFC 3635 dot3StatsFCSErrors", "IEEE 802.3 clause 3.2.9"},
			Title:           "FCS errors on an Ethernet port",
			Description: "The port received frames whose frame check sequence did not match, " +
				"faster than the threshold. The finding names the port, the rate and the " +
				"threshold.",
			Impact: "A frame that fails its checksum was damaged on the wire before it " +
				"arrived. The device on the far end of this cable loses packets in bursts, " +
				"and the loss grows with load.",
			Recommendation: "Swap the patch cable on this port first, then run a " +
				"cable test on the Link page if the errors continue. Check that both " +
				"ends negotiated the same speed and duplex. If the cable tests clean, " +
				"move the device to another switch port to rule out the port itself. " +
				"Fixed when the FCS counter stops climbing across two polls.",
		},
		{
			ID:              DefPacketDiscards,
			RaisesAlert:     true,
			Category:        anomaly.CategoryNetHealth,
			DefaultSeverity: anomaly.SeverityWarning,
			Standards:       []string{"RFC 2863 ifInDiscards/ifOutDiscards"},
			Title:           "Packets discarded on an interface",
			Description: "The port discarded error-free packets faster than the threshold. " +
				"The finding names the port, the discard rate in each direction and the " +
				"threshold.",
			Impact: "A discard is a good packet the port had no room for. Traffic through " +
				"this port loses packets when it is busiest, which shows as slow " +
				"applications and choppy calls at peak times.",
			Recommendation: "Compare the discards with the port's utilization on the " +
				"Interfaces page. Transmit discards at high utilization mean the link is " +
				"oversubscribed: add capacity or apply QoS so voice is queued first. " +
				"Receive discards at low utilization usually mean a VLAN or protocol the " +
				"port does not accept: check the trunk's allowed VLANs. Fixed when two " +
				"polls count no new discards.",
		},
		{
			ID:              DefHighUtilization,
			RaisesAlert:     true,
			Category:        anomaly.CategoryCapacity,
			DefaultSeverity: anomaly.SeverityWarning,
			Standards:       []string{"RFC 2863 ifHCInOctets/ifHCOutOctets"},
			Title:           "Interface utilization high",
			Description: "The port carried more of its line rate than the threshold between " +
				"two polls. The finding names the port, the utilization in each direction " +
				"and the threshold.",
			Impact: "Once a link nears its line rate, queues build and every flow through " +
				"it waits. Interactive traffic on this link slows first.",
			Recommendation: "Open Flows to see which hosts and applications fill the link. " +
				"If one transfer dominates, schedule it off-hours or rate-limit it. If the " +
				"load is broad, upgrade the link or add a member to its port channel. Fixed " +
				"when utilization stays under the threshold for two polls.",
		},
	}
}

// linkDefs are the rules read from a port's state rather than its rates.
func linkDefs() []anomaly.Def {
	return []anomaly.Def{
		{
			ID:              DefHalfDuplex,
			RaisesAlert:     true,
			Category:        anomaly.CategoryNetHealth,
			DefaultSeverity: anomaly.SeverityWarning,
			Standards:       []string{"RFC 3635 dot3StatsDuplexStatus", "IEEE 802.3 clause 28 auto-negotiation"},
			Title:           "Ethernet port running half duplex",
			Description: "The switch reports that an up Ethernet port runs half duplex " +
				"(dot3StatsDuplexStatus halfDuplex). Any port at half duplex is reported: " +
				"no switched link needs it. The finding names the port.",
			Impact: "At half duplex the port cannot send and receive at once. Against a " +
				"full-duplex neighbour every busy moment turns into late collisions and " +
				"FCS errors, and the device on this port gets a fraction of its link " +
				"speed, worst under load.",
			Recommendation: "Compare the speed and duplex settings at both ends of this link. " +
				"Half duplex almost always means one end is fixed and the other " +
				"auto-negotiates and falls back: set both ends to auto, or both to the " +
				"same fixed speed and full duplex. If both are already auto, swap the " +
				"cable, since a damaged pair can fail negotiation. Fixed when the next " +
				"poll reads full duplex and the late-collision counter stops climbing.",
		},
		{
			ID:              DefInterfaceDown,
			RaisesAlert:     true,
			Category:        anomaly.CategoryNetHealth,
			DefaultSeverity: anomaly.SeverityWarning,
			Standards:       []string{"RFC 2863 ifAdminStatus/ifOperStatus/ifAlias"},
			Title:           "Interface down",
			Description: "A port that is administratively up is not operationally up " +
				"(ifOperStatus down, lowerLayerDown, notPresent or dormant). It is " +
				"reported when Seed has seen the port up before, or when the port has " +
				"a description (ifAlias): label a port to have Seed expect it up. An " +
				"unlabelled port that has never been up is an unused port and is left " +
				"alone. The finding names the port and its operational status.",
			Impact: "Whatever this port connects is cut off: the host, phone or " +
				"access point behind it, or every device beyond it when the port is " +
				"an uplink.",
			Recommendation: "Check the far end first: is the device powered, and is " +
				"its port enabled? Then reseat or swap the cable and run a cable test " +
				"on the Link page. lowerLayerDown on a port channel member or VLAN " +
				"interface points at the physical port beneath it. If the port is " +
				"no longer used, shut it down or clear its description. Clears as soon " +
				"as a poll reads the port up, or administratively down.",
		},
	}
}

func resourceDefs() []anomaly.Def {
	return []anomaly.Def{
		{
			ID:              DefHighCPU,
			RaisesAlert:     true,
			Category:        anomaly.CategoryNetHealth,
			DefaultSeverity: anomaly.SeverityWarning,
			Standards:       []string{"RFC 2790 hrProcessorLoad"},
			Title:           "Device CPU load high",
			Description: "The device's average processor load over the last minute was above " +
				"the threshold. The finding gives the load and the threshold.",
			Impact: "A busy control plane answers routing, spanning tree and management " +
				"traffic late. Neighbors can time it out, and changes on this device take " +
				"longer to apply.",
			Recommendation: "Sign in to the device and list its processes by CPU to find " +
				"what is busy. A routing or spanning-tree process points at instability " +
				"elsewhere, so check this device's STP anomalies. A management process " +
				"points at polling or logging load, so lengthen the poll interval. Fixed " +
				"when the load stays under the threshold for two polls.",
		},
		{
			ID:              DefHighMemory,
			RaisesAlert:     true,
			Category:        anomaly.CategoryNetHealth,
			DefaultSeverity: anomaly.SeverityWarning,
			Standards:       []string{"RFC 2790 hrStorageRam", "RFC 2790 hrStorageVirtualMemory"},
			Title:           "Device memory nearly full",
			Description: "The device's RAM or virtual memory in use was above the threshold. The finding gives " +
				"the percentage used, the size and the threshold.",
			Impact: "With little free memory the device can refuse new sessions, drop " +
				"routing adjacencies or restart, taking down every link it carries.",
			Recommendation: "Check the device's memory use by process and compare it with " +
				"its last restart. Use that grows steadily since boot is a leak: plan a " +
				"maintenance restart and look up the vendor's fix for the running " +
				"version. A sudden step is a feature or table growth: check the size of " +
				"its route and MAC tables. Fixed when use stays under the threshold for " +
				"two polls.",
		},
		{
			ID:              DefHighDisk,
			RaisesAlert:     true,
			Category:        anomaly.CategoryNetHealth,
			DefaultSeverity: anomaly.SeverityWarning,
			Standards: []string{
				"RFC 2790 hrStorageFixedDisk", "RFC 2790 hrStorageFlashMemory",
				"RFC 2790 hrStorageRamDisk", "RFC 2790 hrStorageNetworkDisk",
			},
			Title: "Device disk nearly full",
			Description: "A disk or flash volume on the device was fuller than the threshold. The " +
				"finding names the volume, the percentage used and the threshold.",
			Impact: "A full disk stops the device writing logs and saving its " +
				"configuration, so the next change or crash leaves no record.",
			Recommendation: "List the largest files on the named volume: old images, core " +
				"dumps and rotated logs are the usual cause. Remove what is no longer " +
				"needed, keeping the running image and one fallback. Fixed when the " +
				"volume stays under the threshold for two polls.",
		},
	}
}

func deviceDefs() []anomaly.Def {
	return []anomaly.Def{
		{
			ID:              DefDeviceRebooted,
			RaisesAlert:     true,
			Category:        anomaly.CategoryNetHealth,
			DefaultSeverity: anomaly.SeverityWarning,
			Standards:       []string{"RFC 3418 sysUpTime"},
			Title:           "Device restarted",
			Description: "The device's uptime went backwards between two polls, so its " +
				"agent restarted. The finding gives the uptime before and after.",
			Impact: "While the device restarted, every link and service through it was down. " +
				"A restart nobody scheduled is often the first sign of a power, memory or " +
				"software fault.",
			Recommendation: "Ask whether the restart was planned. If not, read the device's " +
				"reset reason and its log from just before the restart, and check the " +
				"power supply and UPS feeding it. A repeat within days is a fault to " +
				"escalate to the vendor with that log. Clears on its own after half an " +
				"hour without another restart.",
		},
		{
			ID:              DefSTPTopologyChange,
			RaisesAlert:     true,
			Category:        anomaly.CategoryNetHealth,
			DefaultSeverity: anomaly.SeverityWarning,
			Standards:       []string{"IEEE 802.1D clause 17", "RFC 4188 dot1dStpTopChanges"},
			Title:           "Spanning-tree topology changed",
			Description: "The bridge counted a spanning-tree topology change since the last " +
				"poll. The finding gives how many, the current root bridge and the local " +
				"ports that changed state.",
			Impact: "Each topology change flushes MAC tables across the VLAN, so for a few " +
				"seconds the switches flood traffic and hosts can lose connectivity.",
			Recommendation: "Find the port that changed state: on the device, the port that " +
				"last went forwarding is usually an access port without PortFast or edge " +
				"mode, flapping with a host. Enable edge mode on access ports. If the root " +
				"bridge changed, check that the intended root has the lowest priority. " +
				"Clears after half an hour without another change.",
		},
	}
}
