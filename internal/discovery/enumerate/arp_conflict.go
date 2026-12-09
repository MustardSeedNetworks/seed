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
	// The probe records what unauthenticated replies tell it, so everything it
	// keeps is bounded: at most conflictMaxAddresses neighbours asked and
	// answered, conflictMaxClaimants hardware addresses per address, and
	// conflictMaxReplies replies read per probe. Four claimants already prove
	// a duplicate; a flood of forged replies cannot grow past these.
	conflictMaxAddresses = 1024
	conflictMaxClaimants = 4
	conflictMaxReplies   = 4096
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
// every address that answered with the hardware addresses that did, sorted and
// normalized as the neighbour table's are.
func probeARP(
	ctx context.Context, opener capture.Opener, iface string, targets []netip.Addr,
) (map[string][]string, error) {
	if len(targets) == 0 {
		return map[string][]string{}, nil
	}
	targets = targets[:min(len(targets), conflictMaxAddresses)]
	mac, source, err := probeSource(iface)
	if err != nil {
		return nil, err
	}
	handle, err := opener.OpenLive(iface, conflictSnaplen, false, conflictReadTimeout)
	if err != nil {
		return nil, fmt.Errorf("open %s for ARP: %w", iface, err)
	}
	defer handle.Close()
	if err = handle.SetBPFFilter("arp"); err != nil {
		return nil, fmt.Errorf("ARP filter on %s: %w", iface, err)
	}

	wanted := make(map[netip.Addr]bool, len(targets))
	for _, target := range targets {
		wanted[target] = true
	}
	replies := make(chan map[netip.Addr]map[string]bool, 1)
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
			return nil, fmt.Errorf("send ARP request for %s on %s: %w", target, iface, frameErr)
		}
	}
	select {
	case <-time.After(conflictListen):
	case <-ctx.Done():
	}
	close(done)
	answered := <-replies
	if err = ctx.Err(); err != nil {
		return nil, fmt.Errorf("ARP probe on %s cut short: %w", iface, err)
	}
	return answersFrom(answered), nil
}

// collectARPReplies reads ARP replies addressed to mac until done closes and
// returns, for each wanted address, the hardware addresses that answered,
// within the probe's caps. It stops reading once it has read
// conflictMaxReplies replies.
func collectARPReplies(
	handle capture.Handle, mac net.HardwareAddr, wanted map[netip.Addr]bool, done <-chan struct{},
) map[netip.Addr]map[string]bool {
	answered := make(map[netip.Addr]map[string]bool)
	for replies := 0; replies < conflictMaxReplies; {
		select {
		case <-done:
			return answered
		default:
		}
		data, _, err := handle.ReadPacketData()
		if errors.Is(err, capture.ErrTimeout) {
			continue
		}
		if err != nil {
			return answered
		}
		addr, from, ok := arpReplyTo(data, mac)
		if !ok || !wanted[addr] {
			continue
		}
		replies++
		recordClaimant(answered, addr, normalizeMac(from.String()))
	}
	<-done
	return answered
}

// recordClaimant adds mac to the hardware addresses that answered for addr,
// unless addr already has conflictMaxClaimants of them or the probe already
// holds conflictMaxAddresses addresses.
func recordClaimant(answered map[netip.Addr]map[string]bool, addr netip.Addr, mac string) {
	claimants, known := answered[addr]
	if !known {
		if len(answered) >= conflictMaxAddresses {
			return
		}
		claimants = make(map[string]bool)
		answered[addr] = claimants
	}
	if len(claimants) < conflictMaxClaimants {
		claimants[mac] = true
	}
}

// answersFrom lists, for each address that answered, its hardware addresses
// sorted.
func answersFrom(answered map[netip.Addr]map[string]bool) map[string][]string {
	answers := make(map[string][]string, len(answered))
	for addr, macs := range answered {
		answers[addr.String()] = slices.Sorted(maps.Keys(macs))
	}
	return answers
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
