package wifianomaly

import "github.com/MustardSeedNetworks/seed/internal/anomaly"

// Exported def IDs are the stable catalog keys. Detections reference these, the
// API/UI key off them, and tests assert against them — so they live as exported
// constants rather than string literals scattered through the rules.
const (
	DefOpenNetwork             = "wifi-open-network"
	DefWEPInUse                = "wifi-wep-in-use"
	DefWPSEnabled              = "wifi-wps-enabled"
	DefPMFNotRequired          = "wifi-pmf-not-required"
	DefSecurityMismatch        = "wifi-security-mismatch"
	DefEvilTwin                = "wifi-evil-twin"
	DefCoChannelContention     = "wifi-co-channel-contention"
	DefAdjacentChannelOverlap  = "wifi-adjacent-channel-overlap"
	DefHiddenSSID              = "wifi-hidden-ssid"
	DefCountryConflict         = "wifi-country-conflict"
	DefStandardMismatch        = "wifi-standard-mismatch"
	DefWPA3TransitionDowngrade = "wifi-wpa3-transition-downgrade"
	DefDefaultSSIDName         = "wifi-default-ssid-name"
	DefSSIDSprawl              = "wifi-ssid-sprawl"
	DefInconsistentRoaming     = "wifi-inconsistent-roaming"
	DefRegulatoryViolation     = "wifi-regulatory-violation"
	DefBSSLoadSaturation       = "wifi-bss-load-saturation"
	DefWideChannel24GHz        = "wifi-wide-channel-2ghz"
	DefChannelWidthMismatch    = "wifi-channel-width-mismatch"
	DefDeauthFlood             = "wifi-deauth-flood"
	DefRogueAPOnLAN            = "wifi-rogue-ap-on-lan"
)

// CapActiveTest names the platform capability required to run an active
// follow-up that transmits frames (e.g. a controlled deauthentication probe to
// confirm a PMF gap). Where the capture adapter does not register it — most
// best-effort/monitor-only setups — the engine degrades the follow-up to a
// guided manual prompt (ADR-0011).
const CapActiveTest = "wifi_active_test"

// Rule names one catalog rule, for a caller that lists rules rather than
// detections.
type Rule struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// CaptureOnlyRules returns the rules that read what only monitor-mode capture
// observes: deauthentication and disassociation frames. A managed-mode scan
// carries no frames, so while no capture runs these rules cannot fire, and a
// caller must report them as unavailable rather than as clear (#2351).
func CaptureOnlyRules() []Rule {
	var out []Rule
	for _, d := range Defs() {
		if d.ID == DefDeauthFlood {
			out = append(out, Rule{ID: d.ID, Title: d.Title})
		}
	}
	return out
}

// WiredDataRules returns the rules that cross-reference the airspace with the
// MAC addresses known on the wired side. While discovery knows no wired MAC
// they cannot fire, and a caller must report them as unavailable rather than as
// clear (#2882).
func WiredDataRules() []Rule {
	var out []Rule
	for _, d := range Defs() {
		if d.ID == DefRogueAPOnLAN {
			out = append(out, Rule{ID: d.ID, Title: d.Title})
		}
	}
	return out
}

// Catalog builds and validates the Wi-Fi anomaly catalog. It fails fast if a
// definition is malformed, so a typo in the data below cannot ship a blank card.
func Catalog() (*anomaly.Catalog, error) {
	return anomaly.NewCatalog(Defs()...)
}

// Defs returns the Wi-Fi anomaly definitions. The copy is authored originally
// with 802.11 citations; severities are the catalog defaults (the engine may
// escalate on recurrence, and a rule may override per detection).
func Defs() []anomaly.Def {
	return []anomaly.Def{
		{
			ID:              DefOpenNetwork,
			Category:        anomaly.CategorySecurity,
			DefaultSeverity: anomaly.SeverityWarning,
			Standards:       []string{"IEEE 802.11-2020 §12"},
			Title:           "Open network (no encryption)",
			Description: "The BSS advertises no robust security network (no RSN information " +
				"element) and no privacy, so all traffic is transmitted in the clear and any " +
				"device in range can join and read it.",
			Impact: "Anyone within radio range can capture user traffic and associate without " +
				"credentials. Acceptable only for a deliberately public/guest segment that is " +
				"isolated from internal resources.",
			Recommendation: "If the SSID is not meant to be public, set it to WPA3-SAE (WPA2-PSK " +
				"where clients need it) on the controller. If it is a guest network, " +
				"confirm from a guest client that internal addresses do not answer, and " +
				"offer OWE so guest traffic is still encrypted. Fixed when the next Wi-Fi " +
				"scan shows an RSN element on every BSSID of the SSID.",
			FollowUps: []anomaly.FollowUp{{
				Kind:   anomaly.FollowUpPrompt,
				Label:  "Confirm intent",
				Action: "Verify whether this open SSID is an intentional, isolated guest network.",
			}},
		},
		{
			ID:              DefWEPInUse,
			Category:        anomaly.CategorySecurity,
			DefaultSeverity: anomaly.SeverityCritical,
			Standards:       []string{"IEEE 802.11-2016 (WEP deprecated)"},
			Title:           "WEP encryption in use",
			Description: "The BSS sets the Privacy bit but advertises no RSN/WPA element, " +
				"indicating Wired Equivalent Privacy. WEP's RC4 keystream and weak IV scheme " +
				"are broken; its use was deprecated by 802.11 and the key is recoverable in minutes.",
			Impact: "An attacker can passively recover the WEP key and decrypt all traffic, then " +
				"join the network as a trusted device. WEP provides effectively no protection.",
			Recommendation: "Change the SSID to WPA2 or WPA3 on the AP and re-join each client with " +
				"the new key. An AP that cannot do WPA2 is end-of-life: replace it, and " +
				"move its clients to another SSID until then. Fixed when the next Wi-Fi " +
				"scan shows an RSN element and no WEP on this BSSID.",
		},
		{
			ID:              DefWPSEnabled,
			Category:        anomaly.CategorySecurity,
			DefaultSeverity: anomaly.SeverityWarning,
			Standards:       []string{"Wi-Fi Simple Configuration (WPS)"},
			Title:           "WPS enabled",
			Description: "The BSS advertises Wi-Fi Protected Setup. The WPS external-registrar PIN " +
				"is vulnerable to online brute force and to offline Pixie-Dust recovery of weak " +
				"nonces, either of which yields the PSK regardless of its strength.",
			Impact: "An attacker can recover the WPA passphrase by attacking WPS rather than the " +
				"passphrase itself, bypassing an otherwise strong key.",
			Recommendation: "Turn WPS off in the AP's wireless security settings; on consumer " +
				"hardware it is often a separate checkbox from the passphrase. Join new " +
				"clients with the passphrase or 802.1X. Fixed when the next scan no " +
				"longer shows the WPS element in this BSSID's beacon.",
		},
		{
			ID:              DefPMFNotRequired,
			Category:        anomaly.CategorySecurity,
			DefaultSeverity: anomaly.SeverityWarning,
			Standards:       []string{"IEEE 802.11w-2009", "IEEE 802.11-2020 §12.2.7"},
			Title:           "Protected Management Frames not required",
			Description: "The BSS runs an RSN security suite but does not require Protected " +
				"Management Frames (802.11w / MFPR=0), so deauthentication and disassociation " +
				"management frames remain unauthenticated.",
			Impact: "Forged deauth/disassoc frames can knock clients off the network, enabling " +
				"denial of service and the disconnect step that evil-twin and handshake-capture " +
				"attacks rely on.",
			Recommendation: "Set Protected Management Frames to required on the SSID. Before that, " +
				"test one client of each model: a client that cannot do 802.11w will no " +
				"longer join, so move it to a separate legacy SSID first. Fixed when the " +
				"next scan reads MFPR=1 in the RSN capabilities of every BSSID.",
			FollowUps: []anomaly.FollowUp{{
				Kind:       anomaly.FollowUpAuto,
				Label:      "Deauth-response test",
				Action:     "Transmit a spoofed deauthentication and observe whether associated clients drop.",
				Capability: CapActiveTest,
			}},
		},
		{
			ID:              DefSecurityMismatch,
			Category:        anomaly.CategorySecurity,
			DefaultSeverity: anomaly.SeverityWarning,
			Standards:       []string{"IEEE 802.11i", "IEEE 802.11-2020 §12"},
			Title:           "Inconsistent security across an SSID",
			Description: "BSSes advertising the same SSID offer materially different security " +
				"suites — at least one strong (WPA2/WPA3) and at least one weak (Open/WEP/WPA). " +
				"A client may silently associate to the weakest radio, and the disparity can " +
				"signal a rogue impersonator advertising a downgraded variant.",
			Impact: "Users believe they are on the protected network while their device joins the " +
				"weak BSS, exposing traffic and credentials to interception or to an attacker's AP.",
			Recommendation: "List the BSSIDs of this SSID on the Wi-Fi page and compare each one's " +
				"security with the controller's AP list. A weak BSSID on a sanctioned AP " +
				"is a profile left behind: apply the SSID's profile to that AP. A weak " +
				"BSSID not on the list is a rogue: walk its signal to find it. Fixed when " +
				"every BSSID of the SSID shows the same security suite.",
			FollowUps: []anomaly.FollowUp{{
				Kind:   anomaly.FollowUpPrompt,
				Label:  "Audit AP configs",
				Action: "Compare the security suite on every sanctioned AP advertising this SSID.",
			}},
		},
		{
			ID:              DefEvilTwin,
			Category:        anomaly.CategorySecurity,
			DefaultSeverity: anomaly.SeverityWarning,
			Standards:       []string{"IEEE 802.11 (BSSID/SSID semantics)"},
			Title:           "Possible evil twin (vendor mismatch)",
			Description: "One SSID is served by access points whose BSSIDs resolve to different " +
				"hardware vendors (OUIs). A homogeneous enterprise WLAN is normally single-vendor; " +
				"an outlier vendor advertising the same network name is a classic evil-twin / " +
				"honeypot signature.",
			Impact: "Clients may associate to an attacker-controlled AP impersonating the trusted " +
				"SSID, exposing them to interception, captive-portal credential theft, and " +
				"on-path attacks.",
			Recommendation: "Compare each BSSID of this SSID, with its vendor, against the " +
				"controller's AP inventory. For a BSSID not in the inventory, follow its " +
				"signal strength on the Wi-Fi page to the strongest point and find the " +
				"device there. Fixed when every BSSID of the SSID belongs to a sanctioned " +
				"AP.",
			FollowUps: []anomaly.FollowUp{{
				Kind:   anomaly.FollowUpPrompt,
				Label:  "Verify inventory",
				Action: "Cross-check the BSSIDs and vendors for this SSID against the AP allowlist.",
			}},
		},
		{
			ID:              DefCoChannelContention,
			Category:        anomaly.CategoryRF,
			DefaultSeverity: anomaly.SeverityWarning,
			Standards:       []string{"IEEE 802.11 (CSMA/CA, DCF)"},
			Title:           "Co-channel contention",
			Description: "Several BSSes share one channel in the same band. Because 802.11 uses " +
				"CSMA/CA, every radio on a channel contends for the same airtime and must defer " +
				"to the others, so capacity is divided rather than added.",
			Impact: "Throughput drops and latency/jitter rise for all networks on the channel as " +
				"the count of co-channel radios grows — the dominant cause of poor Wi-Fi in dense " +
				"deployments.",
			Recommendation: "On the Wi-Fi page, list the APs heard on this channel and their signal. " +
				"Move the APs you control onto other non-overlapping channels, and lower " +
				"transmit power where two of your own APs hear each other above -67 dBm. " +
				"Where 5 or 6 GHz is available, steer capable clients there. Fixed when " +
				"the next scan shows no more than the threshold of APs sharing the " +
				"channel.",
		},
		{
			ID:              DefAdjacentChannelOverlap,
			Category:        anomaly.CategoryRF,
			DefaultSeverity: anomaly.SeverityInfo,
			Standards:       []string{"IEEE 802.11 (2.4 GHz channel plan)"},
			Title:           "Adjacent-channel overlap (2.4 GHz)",
			Description: "A 2.4 GHz BSS operates on a channel other than 1, 6, or 11. In the " +
				"2.4 GHz band a 20 MHz channel overlaps its neighbours, so any channel off the " +
				"1/6/11 plan partially overlaps two non-overlapping channels at once.",
			Impact: "Overlapping energy is treated as noise rather than decodable traffic, raising " +
				"the noise floor and retransmissions for every nearby network — worse than clean " +
				"co-channel sharing.",
			Recommendation: "Move each 2.4 GHz radio you control to channel 1, 6 or 11 at 20 MHz " +
				"width; channels in between overlap two of them. Fixed when the next scan " +
				"shows your 2.4 GHz radios only on 1, 6 and 11.",
		},
		{
			ID:              DefHiddenSSID,
			Category:        anomaly.CategorySecurity,
			DefaultSeverity: anomaly.SeverityInfo,
			Standards:       []string{"IEEE 802.11 (SSID element)"},
			Title:           "Hidden (cloaked) SSID",
			Description: "The BSS beacons with a null/zero-length SSID. SSID cloaking is security " +
				"through obscurity: the network name is still revealed in probe and association " +
				"frames whenever a client connects, and it is trivially recovered by passive " +
				"observation.",
			Impact: "Cloaking provides no real protection while it forces clients to actively probe " +
				"for the network — which leaks the SSID from the client side and can degrade " +
				"battery life and roaming.",
			Recommendation: "Turn SSID broadcast back on and keep the network's protection in " +
				"WPA2/WPA3 with PMF, since a hidden name is still sent by every client " +
				"probing for it. Fixed when the next scan shows the SSID in the beacon.",
		},
		{
			ID:              DefCountryConflict,
			Category:        anomaly.CategoryStandards,
			DefaultSeverity: anomaly.SeverityWarning,
			Standards:       []string{"IEEE 802.11d", "IEEE 802.11-2020 (Country element)"},
			Title:           "Conflicting regulatory domain",
			Description: "Access points in the same airspace advertise different 802.11d country " +
				"codes. Co-located APs should agree on the regulatory domain; a disagreement " +
				"indicates a misconfigured AP or one spoofing a different domain to use channels " +
				"or power levels that are not permitted locally.",
			Impact: "Clients honouring the wrong country element may use illegal channels or " +
				"transmit power, causing interference and potential regulatory violation; a " +
				"spoofed domain can also be a rogue-AP indicator.",
			Recommendation: "Set the same country code on every AP you control, matching where they " +
				"are installed. An AP advertising a different country that is not yours " +
				"is a neighbour or an imported device: note its BSSID and location. Fixed " +
				"when the next scan shows one country code across your APs.",
		},
		{
			ID:              DefStandardMismatch,
			Category:        anomaly.CategoryStandards,
			DefaultSeverity: anomaly.SeverityInfo,
			Standards:       []string{"IEEE 802.11n/ac/ax/be"},
			Title:           "Mixed 802.11 generations across an SSID",
			Description: "BSSes advertising the same SSID support different 802.11 generations " +
				"(e.g. one 802.11n radio alongside an 802.11ax radio). Clients that land on the " +
				"older radio get lower rates and fewer efficiency features (OFDMA, MU-MIMO).",
			Impact: "Inconsistent performance and roaming across the WLAN; the slowest radios can " +
				"also pull down airtime efficiency for the whole cell via protection mechanisms.",
			Recommendation: "List which BSSIDs of the SSID run each 802.11 generation on the Wi-Fi " +
				"page. If an older AP is a leftover, replace or upgrade it; if the mix is " +
				"deliberate, keep the older radios on an SSID for legacy clients only. " +
				"Fixed when the SSID's BSSIDs all advertise the same generation, or the " +
				"mix is recorded as intended.",
		},
		{
			ID:              DefWPA3TransitionDowngrade,
			Category:        anomaly.CategorySecurity,
			DefaultSeverity: anomaly.SeverityInfo,
			Standards:       []string{"WPA3 Specification (transition mode)", "IEEE 802.11-2020 §12"},
			Title:           "WPA3 transition mode (downgrade-capable)",
			Description: "The BSS runs WPA3/WPA2 transition mode, advertising both SAE (WPA3) and " +
				"PSK (WPA2) so legacy clients can still join. An on-path attacker can strip the " +
				"WPA3 offer and force a WPA2 association, defeating SAE's offline-dictionary " +
				"resistance for that client.",
			Impact: "Clients capable of WPA3 may be downgraded to WPA2, exposing the passphrase to " +
				"offline cracking that pure WPA3-SAE would prevent.",
			Recommendation: "Check which clients still join with WPA2 (the controller's client list " +
				"shows the key management). When none do, switch the SSID to WPA3-only " +
				"SAE. Until then, keep PMF required so transition mode cannot be " +
				"stripped. Fixed when the next scan shows SAE without PSK on the SSID.",
		},
		{
			ID:              DefDefaultSSIDName,
			Category:        anomaly.CategorySecurity,
			DefaultSeverity: anomaly.SeverityInfo,
			Standards:       []string{"IEEE 802.11 (SSID element)"},
			Title:           "Default/manufacturer SSID name",
			Description: "The SSID matches a well-known router/manufacturer default (e.g. " +
				"\"linksys\", \"NETGEAR\", \"dlink\"). A default name signals an unconfigured or " +
				"lightly-managed device and often correlates with default credentials and a " +
				"vendor-derivable default passphrase.",
			Impact: "Default-named networks advertise the hardware vendor to an attacker and are " +
				"more likely to retain default management credentials and weak factory keys.",
			Recommendation: "Rename the SSID to something that does not identify the vendor or model, " +
				"and sign in to the device to confirm its admin password and Wi-Fi " +
				"passphrase are no longer the factory ones. Fixed when the next scan no " +
				"longer shows the default name.",
		},
		{
			ID:              DefSSIDSprawl,
			Category:        anomaly.CategoryCapacity,
			DefaultSeverity: anomaly.SeverityInfo,
			Standards:       []string{"IEEE 802.11 (beacon/airtime)"},
			Title:           "SSID sprawl on one AP",
			Description: "A single access point advertises many SSIDs. Every SSID needs its own " +
				"beacon at the beacon interval on every radio, so each extra SSID consumes fixed " +
				"management airtime whether or not any client uses it.",
			Impact: "Excess beacons reduce the airtime available for data, most noticeably in the " +
				"2.4 GHz band and in dense deployments, degrading throughput for every nearby cell.",
			Recommendation: "List the SSIDs this AP broadcasts and the clients on each. Fold SSIDs " +
				"that differ only by purpose into one, placing users on VLANs by 802.1X " +
				"role, and turn off any with no clients. Each SSID beacons separately, so " +
				"every one removed frees airtime. Fixed when the AP broadcasts no more " +
				"than the threshold of SSIDs.",
		},
		{
			ID:              DefInconsistentRoaming,
			Category:        anomaly.CategoryRoaming,
			DefaultSeverity: anomaly.SeverityWarning,
			Standards:       []string{"IEEE 802.11r", "IEEE 802.11k", "IEEE 802.11v"},
			Title:           "Inconsistent roaming support across an SSID",
			Description: "BSSes advertising the same SSID disagree on roaming assistance: some " +
				"advertise 802.11r (fast transition), 802.11k (neighbor reports), or 802.11v (BSS " +
				"transition management) while others do not. Clients roam best when every AP in the " +
				"WLAN offers the same assistance.",
			Impact: "Clients moving between a supporting and a non-supporting AP get slow or failed " +
				"roams, dropped real-time sessions, and sticky-client behaviour.",
			Recommendation: "Compare the 802.11r, k and v settings of each AP serving the SSID on the " +
				"controller and make them the same. If one legacy client fails with " +
				"802.11r, test it first and put it on a separate SSID rather than turning " +
				"roaming off everywhere. Fixed when every BSSID of the SSID advertises " +
				"the same roaming features.",
		},
		{
			ID:              DefRegulatoryViolation,
			Category:        anomaly.CategoryStandards,
			DefaultSeverity: anomaly.SeverityWarning,
			Standards:       []string{"IEEE 802.11d", "ITU/regional 2.4 GHz channel plans"},
			Title:           "Channel not permitted in the declared regulatory domain",
			Description: "The BSS operates on a 2.4 GHz channel that is not allowed in the country " +
				"it advertises (802.11d). Channels 12-13 are not permitted under the US/Canada FCC " +
				"domain, and channel 14 is permitted only in Japan; using them elsewhere violates " +
				"the local regulatory plan.",
			Impact: "Operating outside the permitted channel set can cause interference with " +
				"licensed services and other networks, and is a regulatory-compliance violation; it " +
				"can also indicate a misconfigured or spoofed regulatory domain.",
			Recommendation: "Set the AP's country to where it is installed and move the radio to a " +
				"channel that country allows (for example 1 to 11 under FCC). If the AP " +
				"is not yours, record its BSSID and location for the site owner. Fixed " +
				"when the next scan shows this BSSID on a permitted channel.",
		},
		{
			ID:              DefBSSLoadSaturation,
			Category:        anomaly.CategoryCapacity,
			DefaultSeverity: anomaly.SeverityWarning,
			Standards:       []string{"IEEE 802.11e (BSS Load element)"},
			Title:           "BSS Load channel saturation",
			Description: "The BSS advertises a high channel-utilization figure in its 802.11e BSS " +
				"Load element. Channel utilization measures how much airtime is already busy; a " +
				"sustained high value means little airtime is left for new traffic.",
			Impact: "Clients on a saturated channel see low throughput and high latency/jitter " +
				"regardless of signal strength — the channel itself is the bottleneck.",
			Recommendation: "Check the client count and channel utilization of this BSSID on the " +
				"Wi-Fi page. Move some of its clients by adding an AP or lowering this " +
				"one's power so neighbours take them, and steer dual-band clients to 5 or " +
				"6 GHz. Fixed when the advertised channel utilization stays under the " +
				"threshold on the next scans.",
		},
		{
			ID:              DefWideChannel24GHz,
			Category:        anomaly.CategoryRF,
			DefaultSeverity: anomaly.SeverityInfo,
			Standards:       []string{"IEEE 802.11n (2.4 GHz 40 MHz)"},
			Title:           "Wide channel in 2.4 GHz",
			Description: "The BSS uses a 40 MHz (or wider) channel in the 2.4 GHz band. With only " +
				"three non-overlapping 20 MHz channels (1/6/11), a 40 MHz channel occupies most of " +
				"the band and necessarily overlaps neighbouring networks.",
			Impact: "Wide 2.4 GHz channels raise the noise floor for every nearby network and are " +
				"frequently forced back to 20 MHz by coexistence rules — net throughput often drops.",
			Recommendation: "Set this 2.4 GHz radio to 20 MHz width. A 40 MHz channel in 2.4 GHz " +
				"covers two of the three non-overlapping channels. Use wider channels in " +
				"5 and 6 GHz instead. Fixed when the next scan shows this BSSID at 20 " +
				"MHz.",
		},
		{
			ID:              DefChannelWidthMismatch,
			Category:        anomaly.CategoryRF,
			DefaultSeverity: anomaly.SeverityInfo,
			Standards:       []string{"IEEE 802.11n/ac/ax (channel width)"},
			Title:           "Inconsistent channel width across an SSID",
			Description: "BSSes advertising the same SSID operate at different channel widths. " +
				"Mixed widths across an ESS can cause uneven throughput and complicate channel " +
				"planning as clients roam between radios.",
			Impact: "Clients get inconsistent peak rates depending on which radio they land on, and " +
				"wider radios may overlap channels the planning assumed were clear.",
			Recommendation: "Compare each AP's channel width for this SSID per band on the controller " +
				"and set one width per band. Keep a mix only where it is a planned " +
				"capacity tier, and record it. Fixed when the SSID's BSSIDs report one " +
				"width per band.",
		},
		{
			ID:              DefDeauthFlood,
			Category:        anomaly.CategorySecurity,
			DefaultSeverity: anomaly.SeverityWarning,
			Standards:       []string{"IEEE 802.11-2020 §9.3.3.3", "IEEE 802.11w-2009"},
			Title:           "Deauthentication/disassociation flood",
			Description: "An unusually high number of deauthentication or disassociation management " +
				"frames was attributed to this BSSID within a short window. On a BSS that does not " +
				"require Protected Management Frames these frames are unauthenticated, so a burst is a " +
				"classic management-frame denial-of-service — and the forced-disconnect step that " +
				"evil-twin and handshake-capture attacks rely on.",
			Impact: "Clients are repeatedly knocked off the network, causing dropped sessions and roam " +
				"churn, and the disconnects create the window an attacker uses to capture handshakes or " +
				"lure clients onto a rogue AP.",
			Recommendation: "Note the BSSID and channel in the finding. If the frames come from your " +
				"own AP, read its log for client kicks (band steering or load balancing " +
				"set too aggressively). If not, an attacker or a faulty device is sending " +
				"them: require PMF on the SSID and walk the signal to find the sender. " +
				"Fixed when the deauthentication rate falls below the threshold.",
			FollowUps: []anomaly.FollowUp{{
				Kind:  anomaly.FollowUpPrompt,
				Label: "Locate the deauth source",
				Action: "Watch the affected channel and correlate the deauth burst with a transmitter; " +
					"confirm whether the BSS requires PMF.",
			}},
		},
		{
			ID:              DefRogueAPOnLAN,
			Category:        anomaly.CategoryAuthorization,
			DefaultSeverity: anomaly.SeverityCritical,
			Standards:       []string{"IEEE 802.11", "IEEE 802.1X"},
			Title:           "Rogue AP bridged to the wired LAN",
			Description: "A BSSID observed over the air also appears in the wired network's known " +
				"MAC set (e.g. the ARP/switch table from discovery). An access point whose radio " +
				"MAC is present on the wired side is bridging Wi-Fi traffic onto the LAN — typically " +
				"an unsanctioned AP plugged into a corporate port, not part of the managed wireless.",
			Impact: "An unauthorized bridge exposes the internal network to anyone in radio range, " +
				"bypassing perimeter controls, NAC, and the sanctioned SSID's security policy.",
			Recommendation: "Find the switch port the BSSID's wired MAC sits on: " +
				"search the switch's MAC address table for it (on most switches, show " +
				"mac address-table address <MAC>). If the AP is not sanctioned, shut that " +
				"port and remove the device. If it is sanctioned, add it to the " +
				"authorization list. Fixed when the BSSID's MAC no longer appears on " +
				"the wired network.",
			FollowUps: []anomaly.FollowUp{{
				Kind:  anomaly.FollowUpPrompt,
				Label: "Trace the switch port",
				Action: "Look up the BSSID/MAC in the switch CAM table to find the access port, and " +
					"verify whether the AP is sanctioned.",
			}},
		},
	}
}
