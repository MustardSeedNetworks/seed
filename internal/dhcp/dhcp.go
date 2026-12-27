// Package dhcp measures how long this computer's own DHCP exchanges take, and reads
// its leases.
//
// The Monitor uses the capture port (internal/capture) to see the exchange
// (DISCOVER→OFFER→REQUEST→ACK). The libpcap-backed adapter requires
// root/CAP_NET_RAW; wire it via WithCapture.
package dhcp

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/gopacket/gopacket"
	"github.com/gopacket/gopacket/layers"

	"github.com/MustardSeedNetworks/seed/internal/capture"
	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// Phase represents a DHCP transaction phase.
type Phase string

// DHCP transaction phase constants.
const (
	PhaseDiscover Phase = "discover"
	PhaseOffer    Phase = "offer"
	PhaseRequest  Phase = "request"
	PhaseAck      Phase = "ack"
)

// DHCP protocol constants.
const (
	// dhcpMagicCookie is the DHCP options marker (RFC 2131).
	// This value identifies a BOOTP/DHCP options field.
	dhcpMagicCookie = 0x63825363

	// dhcpMinPacketSize is the minimum DHCP packet size (header + options marker).
	dhcpMinPacketSize = 240

	// dhcpOptionEnd marks the end of DHCP options (RFC 2132).
	dhcpOptionEnd = 255

	// dhcpOptionPad is the padding option in DHCP (RFC 2132).
	dhcpOptionPad = 0

	// dhcpOptionMessageType is the DHCP message type option code (RFC 2132).
	dhcpOptionMessageType = 53

	// clientAddrOffset is where the client's hardware address is (RFC 2131, chaddr).
	clientAddrOffset = 28
	macLen           = 6
)

// DHCP message type constants (RFC 2132 section 9.6).
const (
	dhcpMsgTypeDiscover = 1
	dhcpMsgTypeOffer    = 2
	dhcpMsgTypeRequest  = 3
	dhcpMsgTypeAck      = 5
)

// Packet capture constants.
const (
	// pcapSnapshotLen is the snapshot length for pcap capture.
	// 1600 bytes is sufficient for DHCP packets (typically ~300-600 bytes).
	pcapSnapshotLen = 1600

	// pcapTimeout is the read timeout for pcap packet batching.
	pcapTimeout = 100 * time.Millisecond
)

// DHCP option parsing constants.
const (
	// dhcpOptionHeaderLen is the length of option type + length fields.
	dhcpOptionHeaderLen = 2

	// hexIPv4Len is the expected length of a hex-encoded IPv4 address.
	hexIPv4Len = 4
)

// Timing constants.
const (
	// transactionCleanupInterval is how often to clean up stale transactions.
	transactionCleanupInterval = 30 * time.Second

	// captureEndLimit is how long a stop waits for the capture to end.
	captureEndLimit = time.Second

	microsPerMilli = 1000
)

// Timing is how long a DHCP exchange that ended with an ACK took. A renewal, or the
// return to a known network, begins with the Request: Discover and Offer are zero then.
type Timing struct {
	Discover time.Duration // Time from Discover to Offer
	Offer    time.Duration // Time from Offer to Request
	Request  time.Duration // Time from Request to Ack
	Total    time.Duration // Time from the first message to Ack
	At       time.Time     // When the Ack arrived
}

// TimingMs contains timing in milliseconds for JSON serialization.
// Four DORA packets yield three intervals, and calculateTiming computes
// exactly those three. There was a fourth field, Ack, that nothing could
// populate — ToMs never assigned it, so it serialized as 0 on every response
// and claimed to be a measurement of a phase that does not exist.
type TimingMs struct {
	Discover float64 `json:"discover"`
	Offer    float64 `json:"offer"`
	Request  float64 `json:"request"`
	Total    float64 `json:"total"`
}

// ToMs converts Timing to milliseconds.
func (t *Timing) ToMs() TimingMs {
	ms := func(d time.Duration) float64 { return float64(d.Microseconds()) / microsPerMilli }
	return TimingMs{
		Discover: ms(t.Discover),
		Offer:    ms(t.Offer),
		Request:  ms(t.Request),
		Total:    ms(t.Total),
	}
}

// Transaction represents an in-progress DHCP transaction.
type Transaction struct {
	XID          uint32
	Started      time.Time
	DiscoverTime time.Time
	OfferTime    time.Time
	RequestTime  time.Time
	AckTime      time.Time
	Complete     bool
}

// Monitor watches for DHCP transactions and records timing.
type Monitor struct {
	lifecycle     sync.Mutex // held by Start, Stop and SetInterface, taken before mu
	mu            sync.RWMutex
	running       bool
	interfaceName string
	lastTiming    *Timing
	transactions  map[uint32]*Transaction
	stopChan      chan struct{}
	opener        capture.Opener
	handle        capture.Handle
	hardwareAddr  func(iface string) net.HardwareAddr
	cleanupDone   chan struct{} // Signals cleanup goroutine exit (fixes #841)
	captureDone   chan struct{}
}

// NewMonitor creates a new DHCP monitor. opts inject optional dependencies such
// as the live-capture Opener (WithCapture); the default is the CGO-free no-op.
func NewMonitor(interfaceName string, opts ...Option) *Monitor {
	return &Monitor{
		interfaceName: interfaceName,
		transactions:  make(map[uint32]*Transaction),
		opener:        resolveCapture(opts...),
		hardwareAddr:  hardwareAddrOf,
	}
}

func hardwareAddrOf(iface string) net.HardwareAddr {
	if info, err := net.InterfaceByName(iface); err == nil {
		return info.HardwareAddr
	}
	return nil
}

// Interface returns the name of the interface that the monitor listens on.
func (m *Monitor) Interface() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.interfaceName
}

// Start begins monitoring for DHCP packets.
// Note: Requires root/CAP_NET_RAW for packet capture.
func (m *Monitor) Start() error {
	m.lifecycle.Lock()
	defer m.lifecycle.Unlock()
	return m.start()
}

// start is Start for a caller that holds m.lifecycle.
func (m *Monitor) start() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.running {
		return nil
	}

	// Open pcap handle on the interface
	// Snapshot length of pcapSnapshotLen bytes is enough for DHCP packets
	// Timeout of pcapTimeout for packet batching
	handle, err := m.opener.OpenLive(m.interfaceName, pcapSnapshotLen, false, pcapTimeout)
	if err != nil {
		return err
	}

	// Set BPF filter for DHCP traffic (UDP ports 67 and 68)
	if filterErr := handle.SetBPFFilter("udp and (port 67 or port 68)"); filterErr != nil {
		handle.Close()
		return filterErr
	}

	m.handle = handle
	m.stopChan = make(chan struct{})
	m.cleanupDone = make(chan struct{})
	m.captureDone = make(chan struct{})
	m.running = true

	// Both goroutines get their channels as parameters: the fields are the next
	// capture's once the monitor has been started again.
	go m.capture(handle, handle.LinkType(), m.stopChan, m.captureDone)
	go m.cleanupStaleTransactions(m.stopChan, m.cleanupDone)

	return nil
}

// capture reads from handle until it is stopped. If the capture ends by itself, the monitor
// no longer runs.
func (m *Monitor) capture(
	handle capture.Handle, linkType layers.LinkType, stopChan <-chan struct{}, done chan<- struct{},
) {
	defer close(done)
	m.capturePackets(handle, linkType, stopChan)
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.handle == handle {
		m.endLocked()
		logging.GetLogger().Warn("The capture of DHCP messages ended by itself", "interface", m.interfaceName)
	}
}

// capturePackets runs the packet capture loop. stopChan is passed as a
// parameter rather than read from m.stopChan so Stop's nil-assignment doesn't
// race against this goroutine.
func (m *Monitor) capturePackets(handle capture.Handle, linkType layers.LinkType, stopChan <-chan struct{}) {
	if handle == nil {
		return
	}

	packetSource := gopacket.NewPacketSource(handle, linkType)
	packets := packetSource.Packets()

	for {
		select {
		case <-stopChan:
			return
		case packet, ok := <-packets:
			if !ok {
				return
			}
			m.processPacket(packet)
		}
	}
}

// isDHCPPort checks if the port is a DHCP port (67 server, 68 client).
func isDHCPPort(port layers.UDPPort) bool {
	return port == 67 || port == 68
}

// extractDHCPPayload extracts DHCP payload from a packet, returns nil if invalid.
func extractDHCPPayload(packet gopacket.Packet) []byte {
	udpLayer := packet.Layer(layers.LayerTypeUDP)
	if udpLayer == nil {
		return nil
	}
	udp, ok := udpLayer.(*layers.UDP)
	if !ok || (!isDHCPPort(udp.DstPort) && !isDHCPPort(udp.SrcPort)) {
		return nil
	}

	// Not packet.ApplicationLayer: gopacket decodes the DHCP message itself, and that
	// layer is none.
	payload := udp.Payload
	// DHCP packets must be at least dhcpMinPacketSize bytes (minimum header + options marker)
	if len(payload) < dhcpMinPacketSize {
		return nil
	}

	// Validate the DHCP options marker at offset 236-239.
	magicCookie := binary.BigEndian.Uint32(payload[236:240])
	if magicCookie != dhcpMagicCookie {
		return nil
	}

	return payload
}

// msgTypeToPhase converts a DHCP message type to our Phase enum.
// Returns false if the message type should be ignored.
func msgTypeToPhase(msgType byte) (Phase, bool) {
	switch msgType {
	case dhcpMsgTypeDiscover:
		return PhaseDiscover, true
	case dhcpMsgTypeOffer:
		return PhaseOffer, true
	case dhcpMsgTypeRequest:
		return PhaseRequest, true
	case dhcpMsgTypeAck:
		return PhaseAck, true
	default:
		// Ignore other message types (DECLINE, NAK, RELEASE, INFORM)
		return "", false
	}
}

// processPacket extracts DHCP information from a captured packet.
func (m *Monitor) processPacket(packet gopacket.Packet) {
	payload := extractDHCPPayload(packet)
	if payload == nil || !m.isOwn(payload) {
		return
	}

	// Transaction ID is at offset 4-7 (4 bytes, big endian)
	xid := binary.BigEndian.Uint32(payload[4:8])

	// Find DHCP message type in options (starting at offset 240)
	msgType := findDHCPMessageType(payload[240:])
	phase, ok := msgTypeToPhase(msgType)
	if !ok {
		return
	}

	timestamp := time.Now()
	// Fixes #924: Store metadata in variable to prevent multiple calls
	if meta := packet.Metadata(); meta != nil && !meta.Timestamp.IsZero() {
		timestamp = meta.Timestamp
	}

	logging.GetLogger().Debug("DHCP captured", "phase", phase, "xid", fmt.Sprintf("0x%08x", xid))
	m.RecordPhase(xid, phase, timestamp)
}

// isOwn reports whether the exchange is this computer's: other clients' messages are
// broadcast too. The address is read each time, as a Wi-Fi card can change it.
func (m *Monitor) isOwn(payload []byte) bool {
	m.mu.RLock()
	iface := m.interfaceName
	m.mu.RUnlock()
	own := m.hardwareAddr(iface)
	return len(own) == macLen && bytes.Equal(payload[clientAddrOffset:clientAddrOffset+macLen], own)
}

// findDHCPMessageType searches DHCP options for message type (option 53).
func findDHCPMessageType(options []byte) byte {
	for i := 0; i < len(options)-1; {
		optionType := options[i]

		// End option
		if optionType == dhcpOptionEnd {
			break
		}

		// Pad option
		if optionType == dhcpOptionPad {
			i++
			continue
		}

		// Check length
		if i+1 >= len(options) {
			break
		}
		optionLen := int(options[i+1])
		if i+dhcpOptionHeaderLen+optionLen > len(options) {
			break
		}

		// Option 53 is DHCP Message Type
		if optionType == dhcpOptionMessageType && optionLen >= 1 {
			return options[i+dhcpOptionHeaderLen]
		}

		i += dhcpOptionHeaderLen + optionLen
	}
	return 0
}

// Stop stops monitoring and releases resources.
func (m *Monitor) Stop() {
	m.lifecycle.Lock()
	defer m.lifecycle.Unlock()
	m.stop()
}

// stop is Stop for a caller that holds m.lifecycle. It reports whether the monitor ran.
func (m *Monitor) stop() bool {
	m.mu.Lock()
	if !m.running {
		m.mu.Unlock()
		return false
	}
	cleanupDone, captureDone := m.cleanupDone, m.captureDone
	m.endLocked()
	m.mu.Unlock()

	// Without the lock, which both goroutines take (fixes #841, #942).
	<-cleanupDone
	waitForCapture(captureDone)
	return true
}

// endLocked tells the goroutines to end. The caller holds m.mu, and the monitor runs.
func (m *Monitor) endLocked() {
	m.running = false
	close(m.stopChan)
	m.handle.Close()
	m.handle = nil
}

// waitForCapture waits until a capture that was stopped has handled its last frame. One
// that hangs does not hold up the caller.
func waitForCapture(done <-chan struct{}) {
	select {
	case <-done:
	case <-time.After(captureEndLimit):
		logging.GetLogger().Warn("A capture of DHCP messages did not end in time")
	}
}

// cleanupStaleTransactions periodically removes incomplete transactions older than 2 minutes.
// This prevents unbounded memory growth from incomplete DHCP transactions (fixes #841).
func (m *Monitor) cleanupStaleTransactions(stopChan <-chan struct{}, cleanupDone chan<- struct{}) {
	ticker := time.NewTicker(transactionCleanupInterval)
	defer ticker.Stop()
	defer close(cleanupDone)

	for {
		select {
		case <-stopChan:
			return
		case <-ticker.C:
			m.mu.Lock()
			cutoff := time.Now().Add(-2 * time.Minute)
			for xid, tx := range m.transactions {
				if tx.Started.Before(cutoff) && !tx.Complete {
					delete(m.transactions, xid)
				}
			}
			m.mu.Unlock()
		}
	}
}

// IsRunning returns whether the monitor is active.
func (m *Monitor) IsRunning() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.running
}

// SetInterface changes the monitored interface.
// Fixes #935: Restarts monitoring if it was previously running (like vlan/traffic.go).
func (m *Monitor) SetInterface(name string) error {
	m.lifecycle.Lock()
	defer m.lifecycle.Unlock()
	wasRunning := m.stop()

	m.mu.Lock()
	if m.interfaceName != name {
		// What was measured belongs to the interface before.
		m.lastTiming = nil
		clear(m.transactions)
	}
	m.interfaceName = name
	m.mu.Unlock()

	if wasRunning {
		return m.start()
	}
	return nil
}

// GetLastTiming returns the most recent complete DHCP transaction timing.
func (m *Monitor) GetLastTiming() *Timing {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.lastTiming
}

// RecordPhase records a DHCP phase timestamp (used by packet capture).
func (m *Monitor) RecordPhase(xid uint32, phase Phase, timestamp time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()

	tx, exists := m.transactions[xid]
	// A client whose request was refused starts again, maybe with the same ID.
	if again := exists && phase == PhaseDiscover && !tx.RequestTime.IsZero(); !exists || again {
		tx = &Transaction{
			XID:     xid,
			Started: timestamp,
		}
		m.transactions[xid] = tx
	}

	// A message sent again does not restart the wait, and only the first of several
	// servers' offers ends it.
	first := func(at *time.Time) {
		if at.IsZero() {
			*at = timestamp
		}
	}
	switch phase {
	case PhaseDiscover:
		first(&tx.DiscoverTime)
	case PhaseOffer:
		first(&tx.OfferTime)
	case PhaseRequest:
		first(&tx.RequestTime)
	case PhaseAck:
		tx.AckTime = timestamp
		tx.Complete = true
		m.calculateTiming(tx)
	}
}

// calculateTiming computes the timing from a completed transaction. An ACK whose
// request was not seen tells no time.
func (m *Monitor) calculateTiming(tx *Transaction) {
	if !tx.Complete {
		return
	}
	delete(m.transactions, tx.XID)
	if tx.RequestTime.IsZero() {
		return
	}

	timing := &Timing{Request: tx.AckTime.Sub(tx.RequestTime), At: tx.AckTime}
	timing.Total = timing.Request
	if !tx.DiscoverTime.IsZero() && !tx.OfferTime.IsZero() {
		timing.Discover = tx.OfferTime.Sub(tx.DiscoverTime)
		timing.Offer = tx.RequestTime.Sub(tx.OfferTime)
		timing.Total = tx.AckTime.Sub(tx.DiscoverTime)
	}
	m.lastTiming = timing
}
