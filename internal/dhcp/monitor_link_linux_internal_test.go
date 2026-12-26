//go:build linux && cgo

package dhcp

import (
	"net"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/gopacket/gopacket/layers"
	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/capture/pcap"
)

// TestTheMonitorOutlivesItsLink takes the link away in each way that brings a new lease
// afterwards. It runs in a network namespace of its own: scripts/test-in-netns.sh.
func TestTheMonitorOutlivesItsLink(t *testing.T) {
	if os.Getenv("SEED_NETNS") == "" {
		t.Skip("run scripts/test-in-netns.sh ./internal/dhcp TestTheMonitorOutlivesItsLink")
	}
	own := net.HardwareAddr{2, 0, 0, 0, 0, 1}
	ip := func(args string) {
		t.Helper()
		out, err := exec.CommandContext(t.Context(), "ip", strings.Fields(args)...).CombinedOutput()
		require.NoError(t, err, "ip %s: %s", args, out)
	}
	plugIn := func() {
		ip("link add seed0 address " + own.String() + " type veth peer name other0")
		ip("link set seed0 up")
		ip("link set other0 up")
	}
	plugIn()
	monitor := NewMonitor("seed0", WithCapture(pcap.New()))
	require.NoError(t, monitor.Start())
	t.Cleanup(monitor.Stop)

	const outage = 3 * time.Second
	for _, tt := range []struct {
		name       string
		away, back func()
	}{
		{"never gone", func() {}, func() {}},
		{"cable out and in", func() { ip("link set other0 down") }, func() { ip("link set other0 up") }},
		{"interface down and up", func() { ip("link set seed0 down") }, func() { ip("link set seed0 up") }},
		{"adapter pulled and put back", func() { ip("link del seed0") }, plugIn},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tt.away()
			time.Sleep(outage)
			tt.back()
			back := time.Now()
			// A client asks at once and, unanswered, again every few seconds.
			for try := range 5 {
				sent := exchange(t, own)
				if heard(monitor, sent) {
					t.Logf("exchange %d, %v after the link came back: %+v",
						try+1, sent.Sub(back).Round(time.Millisecond), *monitor.GetLastTiming())
					return
				}
				t.Logf("exchange %d, %v after the link came back, was not heard whole",
					try+1, sent.Sub(back).Round(time.Millisecond))
			}
			t.Error("the monitor hears nothing any more")
		})
	}
}

// exchange sends a whole one from the other end and returns when it began.
func exchange(t *testing.T, client net.HardwareAddr) time.Time {
	t.Helper()
	handle, err := pcap.New().OpenLive("other0", pcapSnapshotLen, false, pcapTimeout)
	require.NoError(t, err)
	defer handle.Close()
	start := time.Now()
	for _, kind := range []layers.DHCPMsgType{
		layers.DHCPMsgTypeDiscover, layers.DHCPMsgTypeOffer, layers.DHCPMsgTypeRequest, layers.DHCPMsgTypeAck,
	} {
		require.NoError(t, handle.WritePacketData(frame(t, start, message{kind: kind, client: client}).Data))
		time.Sleep(20 * time.Millisecond)
	}
	return start
}

func heard(monitor *Monitor, since time.Time) bool {
	for range 20 {
		if got := monitor.GetLastTiming(); got != nil && got.At.After(since) {
			return got.Discover > 0 && got.Offer > 0 && got.Request > 0
		}
		time.Sleep(20 * time.Millisecond)
	}
	return false
}
