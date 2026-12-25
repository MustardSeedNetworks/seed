// SPDX-License-Identifier: BUSL-1.1

//go:build linux

package netif

import (
	"encoding/hex"
	"net"
	"net/netip"
	"testing"
)

func TestTheProbeForAnAddress(t *testing.T) {
	from := net.HardwareAddr{2, 0, 0, 0, 0, 1}
	address := netip.MustParseAddr("192.0.2.10")
	probe := arpProbe(from, address)
	const want = "ffffffffffff" + "020000000001" + "0806" +
		"0001" + "0800" + "06" + "04" + "0001" +
		"020000000001" + "00000000" + "000000000000" + "c000020a"
	if got := hex.EncodeToString(probe); got != want {
		t.Errorf("probe %s, want %s", got, want)
	}
	if _, ok := arpSender(probe, address); ok {
		t.Error("the probe itself counts as a device with the address")
	}
}

func TestWhoHasTheAddress(t *testing.T) {
	address := netip.MustParseAddr("192.0.2.10")
	answer, err := hex.DecodeString("020000000001" + "020000000002" + "0806" +
		"0001" + "0800" + "06" + "04" + "0002" +
		"020000000002" + "c000020a" + "020000000001" + "00000000")
	if err != nil {
		t.Fatal(err)
	}
	if from, ok := arpSender(answer, address); !ok || from.String() != "02:00:00:00:00:02" {
		t.Errorf("answer from %s, %t", from, ok)
	}
	if _, ok := arpSender(answer, netip.MustParseAddr("192.0.2.11")); ok {
		t.Error("an answer for another address counts")
	}
	if _, ok := arpSender(answer[:41], address); ok {
		t.Error("a frame that is cut off counts")
	}
}

func TestNoNetworkToAsk(t *testing.T) {
	if used, err := inUse("lo", netip.MustParseAddr("192.0.2.10")); used || err != nil {
		t.Errorf("%t, %v", used, err)
	}
}
