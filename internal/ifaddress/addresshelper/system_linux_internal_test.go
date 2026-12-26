// SPDX-License-Identifier: BUSL-1.1

//go:build linux

package addresshelper

import (
	"net"
	"net/netip"
	"testing"
)

func TestAddressOfAnotherInterface(t *testing.T) {
	t.Parallel()
	loopback := netip.MustParseAddr("127.0.0.1")
	if !hasAddress("lo", loopback) || !hasAddress("lo", netip.Addr{}) {
		t.Error("lo does not have its own address")
	}
	if hasAddress("no-such-one", loopback) || hasAddress("no-such-one", netip.Addr{}) {
		t.Error("an interface that is not there has an address")
	}
	all, err := net.Interfaces()
	if err != nil {
		t.Fatal(err)
	}
	for _, other := range all {
		if other.Flags&net.FlagLoopback == 0 && hasAddress(other.Name, loopback) {
			t.Errorf("%s has the address of lo", other.Name)
		}
	}
}
