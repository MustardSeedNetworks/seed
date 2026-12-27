package enumerate

import (
	"encoding/binary"
	"net/netip"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// macOSRecord is a record as Darwin 27.4 writes it.
func macOSRecord(ip string, index uint32, inbound uint64) []byte {
	rec := make([]byte, 172)
	binary.LittleEndian.PutUint16(rec, 172)
	rec[2], rec[3] = 5, 0x15
	binary.LittleEndian.PutUint32(rec[4:], index)
	binary.LittleEndian.PutUint32(rec[16:], 3)
	binary.LittleEndian.PutUint64(rec[104:], 1<<33)
	binary.LittleEndian.PutUint64(rec[112:], inbound)
	addr := netip.MustParseAddr(ip).As4()
	rec[136], rec[137] = 16, 2
	copy(rec[140:], addr[:])
	return rec
}

func TestInboundTimes(t *testing.T) {
	got, err := inboundTimes(slices.Concat(
		macOSRecord(
			"192.0.2.1",
			12,
			1798185600,
		),
		macOSRecord("192.0.2.2", 12, 0),
		macOSRecord("192.0.2.1", 26, 1798100000),
	))
	require.NoError(t, err)
	require.Equal(t, map[neighbourKey]time.Time{
		{netip.MustParseAddr("192.0.2.1"), 12}: time.Unix(1798185600, 0),
		{netip.MustParseAddr("192.0.2.2"), 12}: {},
		{netip.MustParseAddr("192.0.2.1"), 26}: time.Unix(1798100000, 0),
	}, got)

	got, err = inboundTimes(nil)
	require.NoError(t, err)
	require.Empty(t, got)
}

func TestDamagedInboundTimesAreAnError(t *testing.T) {
	for name, damage := range map[string]func([]byte) []byte{
		"cut off":          func(rec []byte) []byte { return rec[:151] },
		"cut off at end":   func(rec []byte) []byte { return rec[:170] },
		"length zero":      func(rec []byte) []byte { rec[0], rec[1] = 0, 0; return rec },
		"length too short": func(rec []byte) []byte { rec[0] = 140; return rec },
		"length too long":  func(rec []byte) []byte { rec[1] = 0xff; return rec },
		"another version":  func(rec []byte) []byte { rec[2] = 6; return rec },
		"another type":     func(rec []byte) []byte { rec[3] = 4; return rec },
		"no destination":   func(rec []byte) []byte { rec[16] = 2; return rec },
		"IPv6":             func(rec []byte) []byte { rec[137] = 30; return rec },
		"short address":    func(rec []byte) []byte { rec[136] = 8; return rec },
		"impossible time":  func(rec []byte) []byte { rec[119] = 0xff; return rec },
	} {
		t.Run(name, func(t *testing.T) {
			good := macOSRecord("192.0.2.1", 12, 1798185600)
			got, err := inboundTimes(append(good, damage(macOSRecord("192.0.2.2", 12, 1798185600))...))
			require.Error(t, err)
			require.Nil(t, got)
		})
	}
}

func FuzzInboundTimes(f *testing.F) {
	f.Add(macOSRecord("192.0.2.1", 12, 1798185600))
	f.Fuzz(func(_ *testing.T, rib []byte) { _, _ = inboundTimes(rib) })
}

func windowsTable(states ...uint32) []byte {
	table := binary.LittleEndian.AppendUint64(nil, uint64(len(states)))
	for i, state := range states {
		row := make([]byte, 88)
		row[0] = 2
		copy(row[4:], []byte{192, 0, 2, byte(i)})
		binary.LittleEndian.PutUint32(row[28:], 7)
		copy(row[40:], []byte{2, 0, 0, 0, 0, byte(i)})
		binary.LittleEndian.PutUint32(row[72:], 6)
		binary.LittleEndian.PutUint32(row[76:], state)
		table = append(table, row...)
	}
	return table
}

func TestNetRows(t *testing.T) {
	table := windowsTable(0, 1, 2, 3, 4, 5, 6, 7)
	rows, err := netRows(table, familyIPv4)
	require.NoError(t, err)
	clear(table) // the memory goes back to Windows before the rows are used
	got := map[string]string{}
	for _, row := range rows {
		require.Equal(t, uint32(7), row.index)
		require.Equal(t, row.ip[3], row.mac[5])
		got[row.ip.String()] = row.state
	}
	require.Equal(t, map[string]string{
		"192.0.2.2": "PROBE", "192.0.2.3": "DELAY", "192.0.2.4": "STALE",
		"192.0.2.5": "REACHABLE", "192.0.2.6": "PERMANENT",
	}, got)
}

// Windows lists an address on which it gave up without a MAC address too. Only the IPv6
// sweep wants to know.
func TestARowWithoutAMACAddress(t *testing.T) {
	table := windowsTable(0)
	clear(table[netTableHeaderLen+netRowOffMAC : netTableHeaderLen+netRowOffMACLen+4])
	rows, err := netRows(table, familyIPv4)
	require.NoError(t, err)
	require.Empty(t, rows)
	table[netTableHeaderLen] = windowsIPv6
	rows, err = netRows(table, windowsIPv6)
	require.NoError(t, err)
	require.Len(t, rows, 1)
}

func TestADamagedWindowsTableIsAnError(t *testing.T) {
	whole := windowsTable(5, 5)
	for _, size := range []int{0, 7, 8, len(whole) - 1} {
		_, err := netRows(whole[:size], familyIPv4)
		require.Error(t, err, size)
	}
	whole[8] = 23 // IPv6
	whole[8+88+72] = 0
	rows, err := netRows(whole, familyIPv4)
	require.NoError(t, err)
	require.Empty(t, rows)
}

func TestNetRowsOfIPv6(t *testing.T) {
	table := windowsTable(5, 4, 0)
	table[8+2*88] = windowsIPv6
	row := table[8:]
	row[0] = windowsIPv6
	addr := netip.MustParseAddr("fe80::1").As16()
	copy(row[8:], addr[:])
	row[80] = 1
	rows, err := netRows(table, windowsIPv6)
	require.NoError(t, err)
	require.Len(t, rows, 2, "the other one is IPv4")
	require.Equal(t, neighFailed, rows[1].state)
	require.Equal(t, "fe80::1", rows[0].ip.String())
	require.True(t, rows[0].isRouter)
	require.Equal(t, neighReachable, rows[0].state)
}
