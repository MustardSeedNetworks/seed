//go:build linux

package radio

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/vishvananda/netlink"
)

func TestAVLANCountsAsItsParent(t *testing.T) {
	card := &netlink.Device{Index: 2, Name: "wlan0", OperState: netlink.OperUp}
	vlan := &netlink.Vlan{Index: 5, Name: "wlan0.7", ParentIndex: 2, NetNsID: -1, OperState: netlink.OperUp}
	byIndex := func(index int) (netlink.Link, error) {
		for _, l := range []netlink.Link{card, vlan} {
			if l.Attrs().Index == index {
				return l, nil
			}
		}
		return nil, errors.New("no such interface")
	}
	require.Equal(t, iface{name: "wlan0", real: true, up: true}, describe(vlan, byIndex))

	// Moved into a container, where its parent's number is its own.
	vlan.NetNsID, vlan.ParentIndex = 0, vlan.Index
	require.Equal(t, iface{name: "wlan0.7", real: true, up: true}, describe(vlan, byIndex))
}
