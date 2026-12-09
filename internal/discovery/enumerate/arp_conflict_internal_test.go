package enumerate

import (
	"net"
	"net/netip"
	"slices"
	"testing"

	"github.com/gopacket/gopacket"
	"github.com/gopacket/gopacket/layers"

	"github.com/MustardSeedNetworks/seed/internal/capture"
)

// testMAC is the locally administered address 02:00:00:00:00:last.
func testMAC(last byte) net.HardwareAddr { return net.HardwareAddr{0x02, 0, 0, 0, 0, last} }

// arpReply is the reply from claims to an ARP request for addr sent by to.
func arpReply(t *testing.T, addr string, claims, to net.HardwareAddr) []byte {
	t.Helper()
	eth := &layers.Ethernet{SrcMAC: claims, DstMAC: to, EthernetType: layers.EthernetTypeARP}
	arp := &layers.ARP{
		AddrType: layers.LinkTypeEthernet, Protocol: layers.EthernetTypeIPv4,
		HwAddressSize: ethernetAddrLen, ProtAddressSize: ipv4AddrLen, Operation: layers.ARPReply,
		SourceHwAddress: claims, SourceProtAddress: netip.MustParseAddr(addr).AsSlice(),
		DstHwAddress: to, DstProtAddress: netip.MustParseAddr("10.0.0.99").AsSlice(),
	}
	buf := gopacket.NewSerializeBuffer()
	if err := gopacket.SerializeLayers(buf, gopacket.SerializeOptions{FixLengths: true}, eth, arp); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// scriptedHandle replays frames, then closes drained and times out.
type scriptedHandle struct {
	frames  [][]byte
	drained chan struct{}
}

func (h *scriptedHandle) ReadPacketData() ([]byte, gopacket.CaptureInfo, error) {
	if len(h.frames) == 0 {
		if h.drained != nil {
			close(h.drained)
			h.drained = nil
		}
		return nil, gopacket.CaptureInfo{}, capture.ErrTimeout
	}
	frame := h.frames[0]
	h.frames = h.frames[1:]
	return frame, gopacket.CaptureInfo{CaptureLength: len(frame), Length: len(frame)}, nil
}
func (h *scriptedHandle) SetBPFFilter(string) error    { return nil }
func (h *scriptedHandle) LinkType() layers.LinkType    { return layers.LinkTypeEthernet }
func (h *scriptedHandle) WritePacketData([]byte) error { return nil }
func (h *scriptedHandle) Close()                       {}

func TestARPRequestFrameAsksForTarget(t *testing.T) {
	t.Parallel()
	frame, err := arpRequestFrame(testMAC(0x99), netip.MustParseAddr("10.0.0.99"), netip.MustParseAddr("10.0.0.10"))
	if err != nil {
		t.Fatal(err)
	}
	pkt := gopacket.NewPacket(frame, layers.LayerTypeEthernet, gopacket.Default)
	eth, _ := pkt.Layer(layers.LayerTypeEthernet).(*layers.Ethernet)
	arp, _ := pkt.Layer(layers.LayerTypeARP).(*layers.ARP)
	if eth == nil || arp == nil {
		t.Fatalf("frame is not Ethernet ARP: %v", pkt)
	}
	if eth.DstMAC.String() != layers.EthernetBroadcast.String() || arp.Operation != layers.ARPRequest ||
		!net.IP(arp.DstProtAddress).Equal(net.IPv4(10, 0, 0, 10)) ||
		!net.IP(arp.SourceProtAddress).Equal(net.IPv4(10, 0, 0, 99)) ||
		net.HardwareAddr(arp.SourceHwAddress).String() != testMAC(0x99).String() {
		t.Fatalf("request = %+v / %+v", eth, arp)
	}
}

// Two hardware addresses answering for one address is a conflict; one, or a
// reply to someone else's request, is not.
func TestCollectARPRepliesKeepsOnlyAddressesTwoDevicesAnswer(t *testing.T) {
	t.Parallel()
	other := testMAC(0x77)
	drained := make(chan struct{})
	handle := &scriptedHandle{drained: drained, frames: [][]byte{
		arpReply(t, "10.0.0.10", testMAC(0x10), testMAC(0x99)),
		arpReply(t, "10.0.0.10", testMAC(0x20), testMAC(0x99)),
		arpReply(t, "10.0.0.10", testMAC(0x10), testMAC(0x99)),
		arpReply(t, "10.0.0.11", testMAC(0x10), testMAC(0x99)),
		arpReply(t, "10.0.0.11", testMAC(0x20), other),
		arpReply(t, "10.0.0.12", testMAC(0x10), testMAC(0x99)),
		arpReply(t, "10.0.0.12", testMAC(0x20), testMAC(0x99)),
	}}
	wanted := map[netip.Addr]bool{
		netip.MustParseAddr("10.0.0.10"): true, netip.MustParseAddr("10.0.0.11"): true,
	}
	done := make(chan struct{})
	result := make(chan map[netip.Addr]map[string]bool, 1)
	go func() { result <- collectARPReplies(handle, testMAC(0x99), wanted, done) }()
	<-drained
	close(done)
	got := conflictsFrom(answersFrom(<-result))
	want := map[string][]string{"10.0.0.10": {"02:00:00:00:00:10", "02:00:00:00:00:20"}}
	if len(got) != len(want) || !slices.Equal(got["10.0.0.10"], want["10.0.0.10"]) {
		t.Fatalf("conflicts = %v, want %v", got, want)
	}
}

// A device is flagged only while the last probe saw its address answered
// twice, and the flag clears with the next probe that does not.
func TestDetectDuplicateIPsFollowsTheLastProbe(t *testing.T) {
	t.Parallel()
	d := &DeviceDiscovery{devices: map[string]*DiscoveredDevice{
		"02:00:00:00:00:10": {MAC: "02:00:00:00:00:10", IP: "10.0.0.10"},
		"02:00:00:00:00:30": {MAC: "02:00:00:00:00:30", IP: "10.0.0.30"},
	}}
	d.conflicts = map[string][]string{"10.0.0.10": {"02:00:00:00:00:10", "02:00:00:00:00:20"}}
	d.detectDuplicateIPs()
	owner, bystander := d.devices["02:00:00:00:00:10"], d.devices["02:00:00:00:00:30"]
	if !owner.HasDuplicateIP || !slices.Equal(owner.DuplicateMACs, []string{"02:00:00:00:00:20"}) {
		t.Fatalf("owner = %v %v, want flagged with the claimer", owner.HasDuplicateIP, owner.DuplicateMACs)
	}
	if bystander.HasDuplicateIP {
		t.Fatal("a device whose address one device answered is flagged")
	}
	claimer := d.devices["02:00:00:00:00:20"]
	if claimer == nil || claimer.IP != "10.0.0.10" || !claimer.HasDuplicateIP {
		t.Fatalf("the claimer the neighbour table did not name = %+v, want added at 10.0.0.10 and flagged", claimer)
	}
	d.conflicts = nil
	d.detectDuplicateIPs()
	if owner.HasDuplicateIP || owner.DuplicateMACs != nil {
		t.Fatalf("owner still flagged after a clean probe: %v %v", owner.HasDuplicateIP, owner.DuplicateMACs)
	}
}
