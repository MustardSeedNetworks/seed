//go:build windows

package enumerate

import (
	"context"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestTheStatesMatchGetNetNeighbor compares the reader with Windows' own tool, and sweeps.
// The other computer is a second adapter on a virtual switch: Windows does not answer
// itself for the address of another adapter. It changes this computer's network, so it
// runs in CI only.
func TestTheStatesMatchGetNetNeighbor(t *testing.T) {
	if os.Getenv("CI") == "" {
		t.Skip("it adds network adapters")
	}
	const here, other, byHand = "vEthernet (seedtest)", "vEthernet (seedother)", "fe80::5eed:1"
	powershell := func(command string) string {
		t.Helper()
		out, err := exec.CommandContext(context.WithoutCancel(t.Context()), "powershell", "-NoProfile", "-Command",
			"$ErrorActionPreference = 'Stop'; "+command).CombinedOutput()
		require.NoError(t, err, "%s: %s", command, out)
		return string(out)
	}
	defer powershell("Get-VMSwitch | Where-Object Name -eq seedtest | Remove-VMSwitch -Force")
	powershell("New-VMSwitch -Name seedtest -SwitchType Internal | Out-Null; " +
		"Add-VMNetworkAdapter -ManagementOS -SwitchName seedtest -Name seedother")
	var there string
	require.Eventually(t, func() bool {
		own := interfacePrefixes(other)
		if len(own) == 0 || len(interfacePrefixes(here)) == 0 {
			return false
		}
		there = own[0].Addr().String()
		return true
	}, time.Minute, time.Second)
	card, err := net.InterfaceByName(other)
	require.NoError(t, err)
	mac := normalizeMac(card.HardwareAddr.String())
	powershell("netsh interface ipv6 set interface '" + here + "' basereachabletime=5000 | Out-Null; " +
		"New-NetNeighbor -InterfaceAlias '" + here + "' -IPAddress " + byHand +
		" -LinkLayerAddress 020000005e01 -State Permanent -PolicyStore ActiveStore | Out-Null")

	names := map[string]string{
		"Reachable": neighReachable, "Stale": neighStale, "Delay": neighDelay, "Probe": neighProbe,
		"Permanent": neighPermanent, "Unreachable": neighFailed,
	}
	// both waits until the reader and Windows' tool say that the other computer has a state.
	both := func(state string) {
		t.Helper()
		want := map[string]string{there: state, byHand: neighPermanent}
		require.EventuallyWithT(t, func(c *assert.CollectT) {
			seed, windows := map[string]string{}, map[string]string{}
			table, readErr := readNDPTable(here)
			require.NoError(c, readErr)
			for _, n := range table {
				if want[n.IPv6] != "" {
					seed[n.IPv6] = n.State
				}
			}
			for line := range strings.Lines(powershell("Get-NetNeighbor -AddressFamily IPv6 -InterfaceAlias '" + here +
				"' | ForEach-Object { \"$($_.IPAddress) $($_.State)\" }")) {
				if address, name, _ := strings.Cut(strings.TrimSpace(line), " "); want[address] != "" {
					windows[address] = names[name]
				}
			}
			require.Equal(c, want, windows)
			require.Equal(c, want, seed)
		}, time.Minute, 100*time.Millisecond)
	}

	require.NoError(t, sendEmpty(here, netip.MustParseAddr(there), discardPort))
	both(neighStale)
	s := NewNDPScanner().sweep(t.Context(), here)
	require.NoError(t, s.err)
	require.ElementsMatch(t, []string{there, byHand}, heardAddresses(s))
	require.Empty(t, s.notAsked)

	both(neighStale)
	powershell("Disable-NetAdapter '" + other + "' -Confirm:$false")
	s = NewNDPScanner().sweep(t.Context(), here)
	require.NoError(t, s.err)
	require.Equal(t, []string{byHand}, heardAddresses(s), "the other computer has gone")
	require.NotContains(t, s.notAsked, mac, "so its silence counts")
	both(neighFailed)
}
