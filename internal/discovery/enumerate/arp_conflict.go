package enumerate

// arp_conflict.go asks every neighbour on the local subnet for its hardware
// address by broadcast ARP and keeps every reply. The neighbour table the
// sweep reads holds one hardware address per IP, whichever answered last, so
// it can never show two devices claiming one address at once; a broadcast
// request is answered by each of them.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/netip"
	"slices"
	"time"

	"github.com/gopacket/gopacket"
	"github.com/gopacket/gopacket/layers"

	"github.com/MustardSeedNetworks/seed/internal/capture"
)

const (
	// conflictListen is how long the probe keeps listening after its last
	// request: a slow host's reply is still a claim on the address.
	conflictListen = 1500 * time.Millisecond
	// conflictSnaplen covers an Ethernet header and an ARP body.
	conflictSnaplen = 128
	// conflictReadTimeout bounds each capture read, so the reader notices the
	// listening window close.
	conflictReadTimeout = 50 * time.Millisecond
	// conflictBudget bounds one probe: its requests and its listening window.
	// It is its own, because a sweep often runs to its deadline (seed#3540)
	// and would leave the probe no time to listen.
	conflictBudget = 5 * time.Second
	// The probe records what unauthenticated replies tell it, so what it keeps
	// is bounded: at most conflictMaxAddresses neighbours asked and answered
	// and conflictMaxClaimants hardware addresses per address. It reads every
	// reply until its window closes, so a flood cannot end it early and leave
	// it reporting clean; a claimant past the cap is not kept, and the address
	// is reported saturated, which is itself a sign of ARP spoofing.
	conflictMaxAddresses = 1024
	conflictMaxClaimants = 4
	// conflictClaimants is how many hardware addresses answering for one
	// address make it a duplicate.
	conflictClaimants = 2
	ethernetAddrLen   = 6
	ipv4AddrLen       = 4
)

// errNoProbeSource means the interface has no hardware address or IPv4
// address to ask from.
var errNoProbeSource = errors.New("no Ethernet address and IPv4 address to send ARP from")

// probeARP asks each of targets once by broadcast ARP on iface and returns
// what it heard: every address that answered with the hardware addresses that
// did, sorted and normalized as the neighbour table's are, and the addresses
// that saturated the claimant cap.
func probeARP(
	ctx context.Context, opener capture.Opener, iface string, targets []netip.Addr,
) (arpReplies, error) {
	if len(targets) == 0 {
		return arpReplies{answered: map[netip.Addr]map[string]bool{}, saturated: map[netip.Addr]bool{}}, nil
	}
	targets = targets[:min(len(targets), conflictMaxAddresses)]
	mac, source, err := probeSource(iface)
	if err != nil {
		return arpReplies{}, err
	}
	handle, err := opener.OpenLive(iface, conflictSnaplen, false, conflictReadTimeout)
	if err != nil {
		return arpReplies{}, fmt.Errorf("open %s for ARP: %w", iface, err)
	}
	defer handle.Close()
	if err = handle.SetBPFFilter("arp"); err != nil {
		return arpReplies{}, fmt.Errorf("ARP filter on %s: %w", iface, err)
	}

	wanted := make(map[netip.Addr]bool, len(targets))
	for _, target := range targets {
		wanted[target] = true
	}
	replies := make(chan arpReplies, 1)
	done := make(chan struct{})
	go func() { replies <- collectARPReplies(handle, mac, wanted, done) }()

	for _, target := range targets {
		frame, frameErr := arpRequestFrame(mac, source, target)
		if frameErr == nil {
			frameErr = handle.WritePacketData(frame)
		}
		if frameErr != nil {
			close(done)
			<-replies
			return arpReplies{}, fmt.Errorf("send ARP request for %s on %s: %w", target, iface, frameErr)
		}
	}
	select {
	case <-time.After(conflictListen):
	case <-ctx.Done():
	}
	close(done)
	heard := <-replies
	if err = ctx.Err(); err != nil {
		return arpReplies{}, fmt.Errorf("ARP probe on %s cut short: %w", iface, err)
	}
	return heard, nil
}

// arpReplies is what one probe heard: for each wanted address, the hardware
// addresses that answered for it, and the addresses more claimants answered
// for than the probe keeps.
type arpReplies struct {
	answered  map[netip.Addr]map[string]bool
	saturated map[netip.Addr]bool
}

// collectARPReplies reads every ARP reply addressed to mac until done closes,
// keeping each wanted address's claimants within the probe's caps.
func collectARPReplies(
	handle capture.Handle, mac net.HardwareAddr, wanted map[netip.Addr]bool, done <-chan struct{},
) arpReplies {
	heard := arpReplies{answered: make(map[netip.Addr]map[string]bool), saturated: make(map[netip.Addr]bool)}
	for {
		select {
		case <-done:
			return heard
		default:
		}
		data, _, err := handle.ReadPacketData()
		if errors.Is(err, capture.ErrTimeout) {
			continue
		}
		if err != nil {
			return heard
		}
		addr, from, ok := arpReplyTo(data, mac)
		if !ok || !wanted[addr] {
			continue
		}
		heard.record(addr, normalizeMac(from.String()))
	}
}

// record adds mac to the claimants of addr. A new claimant past
// conflictMaxClaimants is not kept and marks addr saturated; an address past
// conflictMaxAddresses is not kept at all.
func (h arpReplies) record(addr netip.Addr, mac string) {
	claimants, known := h.answered[addr]
	if !known {
		if len(h.answered) >= conflictMaxAddresses {
			return
		}
		claimants = make(map[string]bool)
		h.answered[addr] = claimants
	}
	switch {
	case claimants[mac]:
	case len(claimants) < conflictMaxClaimants:
		claimants[mac] = true
	default:
		h.saturated[addr] = true
	}
}

// answersFrom lists, for each address that answered, its hardware addresses
// sorted.
func answersFrom(heard arpReplies) map[string][]string {
	answers := make(map[string][]string, len(heard.answered))
	for addr, macs := range heard.answered {
		answers[addr.String()] = slices.Sorted(maps.Keys(macs))
	}
	return answers
}

// saturatedFrom lists the addresses more claimants answered for than the
// probe keeps, sorted.
func saturatedFrom(heard arpReplies) []string {
	out := make([]string, 0, len(heard.saturated))
	for addr := range heard.saturated {
		out = append(out, addr.String())
	}
	slices.Sort(out)
	return out
}

// conflictsFrom keeps the addresses more than one hardware address answered.
func conflictsFrom(answers map[string][]string) map[string][]string {
	conflicts := make(map[string][]string)
	for addr, macs := range answers {
		if len(macs) >= conflictClaimants {
			conflicts[addr] = macs
		}
	}
	return conflicts
}

// arpRequestFrame is a broadcast ARP request for target from mac and source.
func arpRequestFrame(mac net.HardwareAddr, source, target netip.Addr) ([]byte, error) {
	eth := &layers.Ethernet{SrcMAC: mac, DstMAC: layers.EthernetBroadcast, EthernetType: layers.EthernetTypeARP}
	arp := &layers.ARP{
		AddrType:          layers.LinkTypeEthernet,
		Protocol:          layers.EthernetTypeIPv4,
		HwAddressSize:     ethernetAddrLen,
		ProtAddressSize:   ipv4AddrLen,
		Operation:         layers.ARPRequest,
		SourceHwAddress:   mac,
		SourceProtAddress: source.AsSlice(),
		DstHwAddress:      make([]byte, ethernetAddrLen),
		DstProtAddress:    target.AsSlice(),
	}
	buf := gopacket.NewSerializeBuffer()
	if err := gopacket.SerializeLayers(buf, gopacket.SerializeOptions{FixLengths: true}, eth, arp); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// arpReplyTo returns the address an ARP reply to mac answers for and the
// hardware address it answered with.
func arpReplyTo(data []byte, mac net.HardwareAddr) (netip.Addr, net.HardwareAddr, bool) {
	pkt := gopacket.NewPacket(data, layers.LayerTypeEthernet, gopacket.NoCopy)
	arp, ok := pkt.Layer(layers.LayerTypeARP).(*layers.ARP)
	if !ok || arp.Operation != layers.ARPReply || !bytes.Equal(arp.DstHwAddress, mac) {
		return netip.Addr{}, nil, false
	}
	// A reply whose ARP sender is not the frame's source is forged or proxied
	// for someone else; either way it is not a claim by the device that sent it.
	eth, ok := pkt.Layer(layers.LayerTypeEthernet).(*layers.Ethernet)
	if !ok || !bytes.Equal(eth.SrcMAC, arp.SourceHwAddress) {
		return netip.Addr{}, nil, false
	}
	addr, ok := netip.AddrFromSlice(arp.SourceProtAddress)
	if !ok || len(arp.SourceHwAddress) != ethernetAddrLen {
		return netip.Addr{}, nil, false
	}
	return addr.Unmap(), net.HardwareAddr(bytes.Clone(arp.SourceHwAddress)), true
}

// probeSource is iface's hardware address and first IPv4 address.
func probeSource(iface string) (net.HardwareAddr, netip.Addr, error) {
	ifi, err := net.InterfaceByName(iface)
	if err != nil {
		return nil, netip.Addr{}, fmt.Errorf("interface %s: %w", iface, err)
	}
	addrs, err := ifi.Addrs()
	if err != nil {
		return nil, netip.Addr{}, fmt.Errorf("%s addresses: %w", iface, err)
	}
	if len(ifi.HardwareAddr) != ethernetAddrLen {
		return nil, netip.Addr{}, fmt.Errorf("%s: %w", iface, errNoProbeSource)
	}
	for _, a := range addrs {
		ipnet, ok := a.(*net.IPNet)
		if !ok {
			continue
		}
		if addr, parsed := netip.AddrFromSlice(ipnet.IP); parsed && addr.Unmap().Is4() {
			return ifi.HardwareAddr, addr.Unmap(), nil
		}
	}
	return nil, netip.Addr{}, fmt.Errorf("%s: %w", iface, errNoProbeSource)
}
