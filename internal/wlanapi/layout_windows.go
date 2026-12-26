// SPDX-License-Identifier: BUSL-1.1

package wlanapi

import (
	"net"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The structures of wlanapi.h. A blank field is padding that C adds and Go would
// not. TestLayouts pins the sizes and offsets.

type dot11SSID struct {
	length uint32
	ssid   [32]byte
}

func (s *dot11SSID) bytes() []byte {
	n := min(int(s.length), len(s.ssid))
	return append([]byte{}, s.ssid[:n]...)
}

type wlanInterfaceInfo struct {
	guid        windows.GUID
	description [256]uint16
	state       uint32
}

type wlanBSSEntry struct {
	ssid          dot11SSID
	phyID         uint32
	bssid         [6]byte
	_             [2]byte
	bssType       uint32
	phyType       uint32
	rssi          int32
	linkQuality   uint32
	inRegDomain   byte
	_             [1]byte
	beaconPeriod  uint16
	_             [4]byte
	timestamp     uint64
	hostTimestamp windows.Filetime
	capability    uint16
	_             [2]byte
	centerFreqKHz uint32
	rateSetLength uint32
	rateSet       [126]uint16
	ieOffset      uint32
	ieSize        uint32
}

type wlanConnectionAttributes struct {
	state           uint32
	mode            uint32
	profile         [256]uint16
	ssid            dot11SSID
	bssType         uint32
	bssid           [6]byte
	_               [2]byte
	phyType         uint32
	phyIndex        uint32
	signalQuality   uint32
	rxRateKbps      uint32
	txRateKbps      uint32
	securityEnabled int32
	oneXEnabled     int32
	auth            Auth
	cipher          Cipher
}

type wlanProfileInfo struct {
	name  [256]uint16
	flags uint32
}

type wlanConnectionParameters struct {
	mode         uint32
	profile      *uint16
	ssid         *dot11SSID
	desiredBSSID unsafe.Pointer
	bssType      uint32
	flags        uint32
}

type wlanNotificationData struct {
	source   uint32
	code     uint32
	guid     windows.GUID
	dataSize uint32
	data     unsafe.Pointer
}

// wlanConnectionNotificationData is what a notification about a connection
// carries, up to the last field read here.
type wlanConnectionNotificationData struct {
	mode            uint32
	profile         [256]uint16
	ssid            dot11SSID
	bssType         uint32
	securityEnabled int32
	reason          uint32
}

const (
	// listHeader is the size of the two DWORDs before the entries of every list.
	listHeader = 8

	stateNotReady     = 0
	stateConnected    = 1
	stateDisconnected = 4

	kHzPerMHz   = 1000
	kbpsPerMbps = 1000

	// maxAge is the oldest scan entry whose time is believed. Some drivers count
	// from the computer's start instead of the calendar, which looks like decades.
	maxAge = 24 * time.Hour
)

func interfacesFrom(list unsafe.Pointer) []Interface {
	infos := unsafe.Slice((*wlanInterfaceInfo)(unsafe.Add(list, listHeader)), *(*uint32)(list))
	interfaces := make([]Interface, 0, len(infos))
	for i := range infos {
		interfaces = append(interfaces, Interface{
			GUID:        infos[i].guid,
			Description: windows.UTF16ToString(infos[i].description[:]),
			Connected:   infos[i].state == stateConnected,
			state:       infos[i].state,
		})
	}
	return interfaces
}

// bssFrom copies the access points out of a WLAN_BSS_LIST. The list begins with
// its size, and nothing outside that is read.
func bssFrom(list unsafe.Pointer, now time.Time) []BSS {
	size, count := uint64(*(*uint32)(list)), uint64(*(*uint32)(unsafe.Add(list, 4)))
	const entrySize = uint64(unsafe.Sizeof(wlanBSSEntry{}))
	if size < listHeader {
		return []BSS{}
	}
	count = min(count, (size-listHeader)/entrySize)
	entries := unsafe.Slice((*wlanBSSEntry)(unsafe.Add(list, listHeader)), count)
	found := make([]BSS, 0, count)
	for i := range entries {
		entry := &entries[i]
		// The elements' offset counts from the start of their entry.
		start := listHeader + uint64(i)*entrySize + uint64(entry.ieOffset)
		var elements []byte
		if entry.ieSize > 0 && start+uint64(entry.ieSize) <= size {
			elements = append(elements, unsafe.Slice((*byte)(unsafe.Add(list, start)), entry.ieSize)...)
		}
		ago, known := age(entry.hostTimestamp, now)
		found = append(found, BSS{
			SSID:       entry.ssid.bytes(),
			BSSID:      append(net.HardwareAddr{}, entry.bssid[:]...),
			RSSI:       int(entry.rssi),
			FreqMHz:    int(entry.centerFreqKHz / kHzPerMHz),
			Capability: entry.capability,
			IEs:        elements,
			SeenAgo:    ago,
			HasSeenAgo: known,
		})
	}
	return found
}

// age is how long before now a BSS was heard, if heard can be a time at all.
func age(heard windows.Filetime, now time.Time) (time.Duration, bool) {
	ago := now.Sub(time.Unix(0, heard.Nanoseconds()))
	if ago < 0 || ago > maxAge {
		return 0, false
	}
	return ago, true
}

func connectionFrom(attrs *wlanConnectionAttributes) Connection {
	return Connection{
		Profile: windows.UTF16ToString(attrs.profile[:]),
		SSID:    attrs.ssid.bytes(),
		BSSID:   append(net.HardwareAddr{}, attrs.bssid[:]...),
		RxMbps:  float64(attrs.rxRateKbps) / kbpsPerMbps,
		TxMbps:  float64(attrs.txRateKbps) / kbpsPerMbps,
		Auth:    attrs.auth,
		Cipher:  attrs.cipher,
	}
}

func profilesFrom(list unsafe.Pointer) []string {
	infos := unsafe.Slice((*wlanProfileInfo)(unsafe.Add(list, listHeader)), *(*uint32)(list))
	names := make([]string, 0, len(infos))
	for i := range infos {
		names = append(names, windows.UTF16ToString(infos[i].name[:]))
	}
	return names
}
