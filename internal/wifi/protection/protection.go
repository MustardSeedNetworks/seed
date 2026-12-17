// Package protection names the access-protection suite a BSS offers. It is
// seed's reading of the facts foundation's dot11 decodes: the decoder reports
// which elements and AKM suites a beacon carries, and this package decides
// what an operator calls that (WPA2, WPA3, transition mode).
package protection

import "github.com/MustardSeedNetworks/foundation/pkg/dot11"

// Suite is a protection suite, weakest to strongest. Unknown is the zero
// value: a BSS seen only through client traffic, with no beacon decoded yet.
type Suite uint8

// Suite values.
const (
	Unknown  Suite = iota
	Open           // no encryption
	WEP            // Privacy bit set, no RSN or WPA element; deprecated (802.11-2016)
	WPA            // vendor WPA1 / TKIP; deprecated (802.11-2012)
	WPA2           // RSN with PSK or 802.1X
	WPA3           // RSN with SAE, OWE or Suite B
	WPA2WPA3       // WPA3 transition mode: SAE offered beside PSK or 802.1X
)

// String renders the suite (protocol nouns kept verbatim).
func (s Suite) String() string {
	switch s {
	case Open:
		return "Open"
	case WEP:
		return "WEP"
	case WPA:
		return "WPA"
	case WPA2:
		return "WPA2"
	case WPA3:
		return "WPA3"
	case WPA2WPA3:
		return "WPA2/WPA3"
	case Unknown:
		return "Unknown"
	default:
		return "Unknown"
	}
}

// Classify names the suite a BSS advertises. An RSN element outranks a vendor
// WPA element, and with neither the Privacy bit tells WEP from Open. An RSN
// element truncated before its AKM list still reads as WPA2.
func Classify(p dot11.Protection) Suite {
	switch {
	case p.RSN:
		return rsnSuite(p.AKMs)
	case p.WPA:
		return WPA
	case p.Privacy:
		return WEP
	default:
		return Open
	}
}

// rsnSuite reads the AKM list. A WPA2-class suite offered beside SAE lets a
// WPA2 client join, which is the transition mode the downgrade rule flags.
func rsnSuite(akms []dot11.AKM) Suite {
	sae, legacy, wpa3Only := false, false, false
	for _, a := range akms {
		switch a {
		case dot11.AKMSAE, dot11.AKMFTSAE, dot11.AKMSAEExt, dot11.AKMFTSAEExt:
			sae = true
		case dot11.AKMPSK, dot11.AKMFTPSK, dot11.AKMPSKSHA256,
			dot11.AKM8021X, dot11.AKMFT8021X, dot11.AKM8021XSHA256:
			legacy = true
		case dot11.AKMOWE, dot11.AKM8021XSuiteB, dot11.AKM8021XSuiteB192, dot11.AKMFT8021XSHA384:
			wpa3Only = true
		}
	}
	switch {
	case sae && legacy:
		return WPA2WPA3
	case sae || wpa3Only:
		return WPA3
	default:
		return WPA2
	}
}
