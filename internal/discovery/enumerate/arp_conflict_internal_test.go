package enumerate

import (
	"net"
	"net/netip"
	"slices"
	"testing"
	"time"

	"github.com/gopacket/gopacket"
	"github.com/gopacket/gopacket/layers"

	"github.com/MustardSeedNetworks/seed/internal/capture"
)

// testMAC is the locally administered address 02:00:00:00:00:last.
func testMAC(last byte) net.HardwareAddr { return net.HardwareAddr{0x02, 0, 0, 0, 0, last} }

// arpReply is the reply from claims to an ARP request for addr sent by to.
func arpReply(t *testing.T, addr string, claims, to net.HardwareAddr) []byte {
	t.Helper()
	return arpFrame(t, addr, claims, claims, to)
}

// arpFrame is an ARP reply claiming addr for claims, sent in a frame from src.
func arpFrame(t *testing.T, addr string, src, claims, to net.HardwareAddr) []byte {
	t.Helper()
	eth := &layers.Ethernet{SrcMAC: src, DstMAC: to, EthernetType: layers.EthernetTypeARP}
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
	if _, added := d.devices["02:00:00:00:00:20"]; added || len(d.devices) != 2 {
		t.Fatalf("a hardware address seen only in the probe became a device: %v", d.devices)
	}
	if got := d.IPConflicts()["10.0.0.10"]; !slices.Equal(got, []string{"02:00:00:00:00:10", "02:00:00:00:00:20"}) {
		t.Fatalf("IPConflicts = %v, want the owner and the claimer as evidence", got)
	}
	d.conflicts = nil
	d.detectDuplicateIPs()
	if owner.HasDuplicateIP || owner.DuplicateMACs != nil {
		t.Fatalf("owner still flagged after a clean probe: %v %v", owner.HasDuplicateIP, owner.DuplicateMACs)
	}
}

// collect runs collectARPReplies over frames until the script is drained.
func collect(t *testing.T, frames [][]byte, wanted map[netip.Addr]bool) map[netip.Addr]map[string]bool {
	t.Helper()
	drained := make(chan struct{})
	handle := &scriptedHandle{drained: drained, frames: frames}
	done := make(chan struct{})
	result := make(chan map[netip.Addr]map[string]bool, 1)
	go func() { result <- collectARPReplies(handle, testMAC(0x99), wanted, done) }()
	<-drained
	close(done)
	return <-result
}

func wantAddrs(addrs ...string) map[netip.Addr]bool {
	wanted := make(map[netip.Addr]bool, len(addrs))
	for _, a := range addrs {
		wanted[netip.MustParseAddr(a)] = true
	}
	return wanted
}

// A reply whose ARP sender differs from its frame's source is not a claim by
// the device that sent it, so it never counts as a claimant.
func TestARPReplyWithForgedSenderIsDropped(t *testing.T) {
	t.Parallel()
	got := collect(t, [][]byte{
		arpReply(t, "10.0.0.10", testMAC(0x10), testMAC(0x99)),
		arpFrame(t, "10.0.0.10", testMAC(0x66), testMAC(0x20), testMAC(0x99)),
	}, wantAddrs("10.0.0.10"))
	if conflicts := conflictsFrom(answersFrom(got)); len(conflicts) != 0 {
		t.Fatalf("a forged sender made a conflict: %v", conflicts)
	}
	if len(got[netip.MustParseAddr("10.0.0.10")]) != 1 {
		t.Fatalf("claimants = %v, want only the owner", got)
	}
}

// However many hardware addresses answer for one address, at most
// conflictMaxClaimants are kept.
func TestARPClaimantsPerAddressAreCapped(t *testing.T) {
	t.Parallel()
	var frames [][]byte
	for i := range conflictMaxClaimants + 6 {
		frames = append(frames, arpReply(t, "10.0.0.10", testMAC(byte(0x10+i)), testMAC(0x99)))
	}
	got := collect(t, frames, wantAddrs("10.0.0.10"))
	if n := len(got[netip.MustParseAddr("10.0.0.10")]); n != conflictMaxClaimants {
		t.Fatalf("kept %d claimants, want the cap of %d", n, conflictMaxClaimants)
	}
}

// The probe holds at most conflictMaxAddresses answered addresses.
func TestARPAnsweredAddressesAreCapped(t *testing.T) {
	t.Parallel()
	answered := make(map[netip.Addr]map[string]bool)
	base := netip.MustParseAddr("10.0.0.0")
	addr := base
	for range conflictMaxAddresses + 10 {
		addr = addr.Next()
		recordClaimant(answered, addr, "02:00:00:00:00:10")
	}
	if len(answered) != conflictMaxAddresses {
		t.Fatalf("held %d addresses, want the cap of %d", len(answered), conflictMaxAddresses)
	}
	recordClaimant(answered, base.Next(), "02:00:00:00:00:20")
	if len(answered[base.Next()]) != 2 {
		t.Fatal("an address already held stopped taking claimants at the address cap")
	}
}

// The probe stops reading after conflictMaxReplies replies, so a flood cannot
// keep it busy or growing: the reply after the cap, from a second claimant,
// is never read.
func TestARPRepliesPerProbeAreCapped(t *testing.T) {
	t.Parallel()
	frames := make([][]byte, 0, conflictMaxReplies+1)
	for range conflictMaxReplies {
		frames = append(frames, arpReply(t, "10.0.0.10", testMAC(0x10), testMAC(0x99)))
	}
	frames = append(frames, arpReply(t, "10.0.0.10", testMAC(0x20), testMAC(0x99)))
	drained := make(chan struct{})
	handle := &scriptedHandle{drained: drained, frames: frames}
	done := make(chan struct{})
	result := make(chan map[netip.Addr]map[string]bool, 1)
	go func() { result <- collectARPReplies(handle, testMAC(0x99), wantAddrs("10.0.0.10"), done) }()
	select {
	case <-drained:
		t.Fatal("the probe read every reply; the cap did not stop it")
	case <-time.After(time.Second):
	}
	close(done)
	got := <-result
	if len(handle.frames) != 1 || len(got[netip.MustParseAddr("10.0.0.10")]) != 1 {
		t.Fatalf("left %d frames unread and kept %v; want the last reply unread", len(handle.frames), got)
	}
}
