package enumerate

import (
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"time"
)

// This file reads the records of the macOS and Windows neighbour tables. It is
// built everywhere, so that its tests are too.

// The layout of struct rt_msghdr_ext in macOS's <net/route_private.h>, which is
// not part of the public headers: another version or length is an error.
const (
	rtExtVersion      = 5
	rtExtType         = 0x15 // RTM_GET_EXT
	rtExtHeaderLen    = 136
	rtExtOffVersion   = 2
	rtExtOffType      = 3
	rtExtOffIndex     = 4
	rtExtOffAddrs     = 16
	rtExtOffInbound   = 112
	rtExtDestination  = 1 // RTA_DST: the first address is that of the neighbour
	sockaddrInLen     = 16
	sockaddrInOffIP   = 4
	sockaddrOffFamily = 1
	familyIPv4        = 2
)

// neighbourKey tells apart the entries of one address on several interfaces.
type neighbourKey struct {
	addr  netip.Addr
	index int
}

// inboundTimes reads from the records of NET_RT_DUMPX_FLAGS when each neighbour
// stops counting as heard, going by its own frames. The zero time is for an entry
// without a limit. The outbound time next to it is renewed by our own requests.
func inboundTimes(rib []byte) (map[neighbourKey]time.Time, error) {
	order := binary.LittleEndian
	times := make(map[neighbourKey]time.Time)
	for len(rib) > 0 {
		if len(rib) < rtExtHeaderLen+sockaddrInLen {
			return nil, fmt.Errorf("neighbour record cut off after %d bytes", len(rib))
		}
		size := int(order.Uint16(rib))
		if version, kind := rib[rtExtOffVersion], rib[rtExtOffType]; version != rtExtVersion || kind != rtExtType {
			return nil, fmt.Errorf("neighbour record of version %d, type %d", version, kind)
		}
		if size < rtExtHeaderLen+sockaddrInLen || size > len(rib) {
			return nil, fmt.Errorf("neighbour record of %d bytes, %d left", size, len(rib))
		}
		dst := rib[rtExtHeaderLen:size]
		if order.Uint32(rib[rtExtOffAddrs:])&rtExtDestination == 0 || int(dst[0]) < sockaddrInLen ||
			dst[sockaddrOffFamily] != familyIPv4 {
			return nil, errors.New("neighbour record without an IPv4 address")
		}
		var until time.Time
		if seconds := order.Uint64(rib[rtExtOffInbound:]); seconds != 0 {
			if seconds > maxUnixSeconds {
				return nil, fmt.Errorf("neighbour record with the time %d", seconds)
			}
			until = time.Unix(int64(seconds), 0)
		}
		addr := netip.AddrFrom4([4]byte(dst[sockaddrInOffIP:]))
		times[neighbourKey{addr, int(order.Uint32(rib[rtExtOffIndex:]))}] = until
		rib = rib[size:]
	}
	return times, nil
}

// maxUnixSeconds is the end of the year 9999.
const maxUnixSeconds = 253402300799

// The layout of MIB_IPNET_TABLE2 and MIB_IPNET_ROW2 in Windows's <netioapi.h>.
const (
	netTableHeaderLen = 8
	netRowLen         = 88
	netRowOffIP       = 4
	netRowOffIndex    = 28
	netRowOffMAC      = 40
	netRowOffMACLen   = 72
	netRowOffState    = 76
)

// netRow is one entry of the Windows neighbour table.
type netRow struct {
	ip    net.IP
	index uint32
	mac   []byte
	state string
}

// netRows reads the resolved IPv4 entries of a MIB_IPNET_TABLE2. An entry that is
// unreachable or incomplete is left out, as FAILED and INCOMPLETE are on Linux.
func netRows(table []byte) ([]netRow, error) {
	order := binary.LittleEndian
	if len(table) < netTableHeaderLen {
		return nil, fmt.Errorf("neighbour table of %d bytes", len(table))
	}
	count := int(order.Uint32(table))
	if len(table) < netTableHeaderLen+count*netRowLen {
		return nil, fmt.Errorf("neighbour table of %d bytes for %d rows", len(table), count)
	}
	states := map[uint32]string{2: neighProbe, 3: neighDelay, 4: neighStale, 5: neighReachable, 6: neighPermanent}
	rows := make([]netRow, 0, count)
	for i := range count {
		row := table[netTableHeaderLen+i*netRowLen:][:netRowLen]
		state, resolved := states[order.Uint32(row[netRowOffState:])]
		if !resolved || order.Uint16(row) != familyIPv4 || order.Uint32(row[netRowOffMACLen:]) != macLen {
			continue
		}
		rows = append(rows, netRow{
			ip:    net.IP(row[netRowOffIP:][:net.IPv4len]),
			index: order.Uint32(row[netRowOffIndex:]),
			mac:   row[netRowOffMAC:][:macLen],
			state: state,
		})
	}
	return rows, nil
}

// macLen is the length of an Ethernet address.
const macLen = 6
