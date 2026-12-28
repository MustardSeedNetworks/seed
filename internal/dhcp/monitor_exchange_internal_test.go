package dhcp

import (
	"net"
	"testing"
	"time"

	"github.com/gopacket/gopacket"
	"github.com/gopacket/gopacket/layers"
	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/capture/capturetest"
)

type message struct {
	kind   layers.DHCPMsgType
	after  time.Duration
	client net.HardwareAddr
}

func frame(t *testing.T, start time.Time, m message) capturetest.Frame {
	t.Helper()
	broadcast := net.HardwareAddr{0xff, 0xff, 0xff, 0xff, 0xff, 0xff}
	ip := &layers.IPv4{Version: 4, TTL: 64, Protocol: layers.IPProtocolUDP, SrcIP: net.IPv4zero, DstIP: net.IPv4bcast}
	udp := &layers.UDP{SrcPort: 68, DstPort: 67}
	require.NoError(t, udp.SetNetworkLayerForChecksum(ip))
	buffer := gopacket.NewSerializeBuffer()
	require.NoError(
		t,
		gopacket.SerializeLayers(buffer, gopacket.SerializeOptions{FixLengths: true, ComputeChecksums: true},
			&layers.Ethernet{SrcMAC: m.client, DstMAC: broadcast, EthernetType: layers.EthernetTypeIPv4}, ip, udp,
			&layers.DHCPv4{
				Operation: layers.DHCPOpRequest, HardwareType: layers.LinkTypeEthernet, HardwareLen: macLen,
				Xid: 7, ClientHWAddr: m.client,
				Options: layers.DHCPOptions{layers.NewDHCPOption(layers.DHCPOptMessageType, []byte{byte(m.kind)})},
			}),
	)
	data := buffer.Bytes()
	return capturetest.Frame{Data: data, Info: gopacket.CaptureInfo{
		Timestamp: start.Add(m.after), CaptureLength: len(data), Length: len(data),
	}}
}

func TestTheMonitorTimesThisComputersOwnExchange(t *testing.T) {
	own := net.HardwareAddr{2, 0, 0, 0, 0, 1}
	other := net.HardwareAddr{2, 0, 0, 0, 0, 2}
	const ms = time.Millisecond
	for name, tt := range map[string]struct {
		messages []message
		want     *Timing
	}{
		"a new address": {
			[]message{
				{layers.DHCPMsgTypeDiscover, 0, own},
				{layers.DHCPMsgTypeOffer, 20 * ms, own},
				{layers.DHCPMsgTypeRequest, 21 * ms, own},
				{layers.DHCPMsgTypeAck, 51 * ms, own},
			},
			&Timing{Discover: 20 * ms, Offer: ms, Request: 30 * ms, Total: 51 * ms},
		},
		"a renewal": {
			[]message{{layers.DHCPMsgTypeRequest, 0, own}, {layers.DHCPMsgTypeAck, 5 * ms, own}},
			&Timing{Request: 5 * ms, Total: 5 * ms},
		},
		"a message sent again, and two servers": {
			[]message{
				{layers.DHCPMsgTypeDiscover, 0, own},
				{layers.DHCPMsgTypeDiscover, 1000 * ms, own},
				{layers.DHCPMsgTypeOffer, 1010 * ms, own},
				{layers.DHCPMsgTypeOffer, 1200 * ms, own},
				{layers.DHCPMsgTypeRequest, 1011 * ms, own},
				{layers.DHCPMsgTypeAck, 1020 * ms, own},
			},
			&Timing{Discover: 1010 * ms, Offer: ms, Request: 9 * ms, Total: 1020 * ms},
		},
		"refused, then a new address with the same ID": {
			[]message{
				{layers.DHCPMsgTypeRequest, 0, own},
				{layers.DHCPMsgTypeNak, 2 * ms, own},
				{layers.DHCPMsgTypeDiscover, 100 * ms, own},
				{layers.DHCPMsgTypeOffer, 110 * ms, own},
				{layers.DHCPMsgTypeRequest, 111 * ms, own},
				{layers.DHCPMsgTypeAck, 115 * ms, own},
			},
			&Timing{Discover: 10 * ms, Offer: ms, Request: 4 * ms, Total: 15 * ms},
		},
		"another computer": {
			[]message{{layers.DHCPMsgTypeRequest, 0, other}, {layers.DHCPMsgTypeAck, 5 * ms, other}}, nil,
		},
		"only the end": {[]message{{layers.DHCPMsgTypeAck, 0, own}}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			start := time.Now()
			opener := &capturetest.ReplayOpener{LinkType: layers.LinkTypeEthernet}
			// The last frame is one that every case ends with: once it is recorded, the
			// others are too. No case has a message at its time.
			last := message{layers.DHCPMsgTypeRequest, 2000 * ms, own}
			for _, m := range tt.messages {
				opener.Frames = append(opener.Frames, frame(t, start, m))
			}
			opener.Frames = append(opener.Frames, frame(t, start, last))
			if tt.want != nil {
				tt.want.At = start.Add(tt.messages[len(tt.messages)-1].after)
			}
			monitor := NewMonitor("eth0", WithCapture(opener))
			monitor.hardwareAddr = func(string) net.HardwareAddr { return own }
			require.NoError(t, monitor.Start())
			t.Cleanup(monitor.Stop)

			require.Eventually(t, func() bool {
				monitor.mu.RLock()
				defer monitor.mu.RUnlock()
				return len(monitor.transactions) == 1 && monitor.transactions[7].Started.Equal(start.Add(last.after))
			}, 5*time.Second, ms)
			got := monitor.GetLastTiming()
			if tt.want == nil {
				require.Nil(t, got)
				return
			}
			require.NotNil(t, got)
			require.True(t, tt.want.At.Equal(got.At))
			tt.want.At = got.At
			require.Equal(t, tt.want, got)

			opener.Frames = nil // eth1 has not seen the exchange
			require.NoError(t, monitor.SetInterface("eth1"))
			require.Nil(t, monitor.GetLastTiming(), "measured on the interface before")
		})
	}
}
