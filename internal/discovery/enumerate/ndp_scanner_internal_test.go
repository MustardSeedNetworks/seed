//go:build linux || windows

package enumerate

import (
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/require"
)

func TestNDPScannerFollowsTheInterface(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ns := NewNDPScanner("test0")
		ns.readTable = func(name string) ([]NDPNeighbor, error) {
			return []NDPNeighbor{{IPv6: "fe80::" + name[4:], MAC: "02:00:00:00:00:01"}}, nil
		}
		require.NoError(t, ns.Start())
		synctest.Wait()
		require.Contains(t, ns.GetNeighbors(), "fe80::0")

		ns.SetInterface("test1")
		synctest.Wait() // no time passes, so no tick helps
		require.Len(t, ns.GetNeighbors(), 1)
		require.Contains(t, ns.GetNeighbors(), "fe80::1")

		require.NoError(t, ns.Stop())
	})
}

func TestNDPScannerDropsWhatItReadOnTheInterfaceBefore(t *testing.T) {
	ns := NewNDPScanner("test0")
	ns.readTable = func(string) ([]NDPNeighbor, error) {
		ns.SetInterface("test1")
		return []NDPNeighbor{{IPv6: "fe80::1", MAC: "02:00:00:00:00:01"}}, nil
	}
	require.NoError(t, ns.scanNeighborTable())
	require.Empty(t, ns.GetNeighbors())
}

// An entry on its way to being resolved again has no address for a moment.
func TestNDPScannerKeepsAKnownMAC(t *testing.T) {
	ns := NewNDPScanner("test0")
	mac := "02:00:00:00:00:01"
	ns.readTable = func(string) ([]NDPNeighbor, error) {
		return []NDPNeighbor{{IPv6: "fe80::1", MAC: mac}}, nil
	}
	require.NoError(t, ns.scanNeighborTable())
	mac = ""
	require.NoError(t, ns.scanNeighborTable())
	require.Equal(t, "02:00:00:00:00:01", ns.GetNeighbors()["fe80::1"].MAC)
}
