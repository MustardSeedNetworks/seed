package dhcp

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/gopacket/gopacket"
	"github.com/gopacket/gopacket/layers"

	"github.com/MustardSeedNetworks/seed/internal/capture"
	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// Fixes #907: Limits for detected servers map to prevent unbounded growth.
const (
	maxDetectedServers = 1000           // Maximum number of tracked servers
	serverExpiry       = 24 * time.Hour // Expire servers not seen in 24 hours
)

// MaxServerDevices is how many devices are kept for one server address, and how
// many hardware addresses a known server can have. A sender makes them up freely.
const MaxServerDevices = 8

// The quiet window is checked quietChecks times a window, and at least once a
// maxQuietTick, which bounds how long a server that stopped offering stays
// reported past its window.
const (
	quietChecks  = 2
	maxQuietTick = time.Minute
)

// Packet capture constants for rogue detection.
const (
	// roguePcapSnapshotLen is the snapshot length for pcap capture in rogue detection.
	// 1024 bytes is sufficient for DHCP packets in this context.
	roguePcapSnapshotLen = 1024

	// roguePcapTimeout is the read timeout for pcap in rogue detection.
	roguePcapTimeout = 100 * time.Millisecond
)

// KnownServer is a DHCP server the operator vouches for.
type KnownServer struct {
	Address string
	// HardwareAddresses are the devices that may offer as Address. Behind a relay
	// that is the router that passed the offer on. With none, only the address is
	// compared, and any device may offer as it.
	HardwareAddresses []string
}

// SharedAddress is a known server listed without a hardware address, as which
// several devices offered. Which of them is the real one cannot be told.
type SharedAddress struct {
	IP string
	// MACs are the devices, at most [MaxServerDevices].
	MACs []string
	// since is when the second of the devices last offered.
	since time.Time
}

// device is what the detector tells servers apart by.
type device struct{ ip, mac string }

// RogueServer is one device that offered as a DHCP server.
type RogueServer struct {
	IP           string    `json:"ip"`
	MAC          string    `json:"mac"`
	FirstSeen    time.Time `json:"firstSeen"`
	LastSeen     time.Time `json:"lastSeen"`
	OfferCount   int       `json:"offerCount"`
	IsAuthorized bool      `json:"isAuthorized"` // false for rogue servers
	// Corroborated is true once an offer's server identifier matched the IP
	// source address it was sent from. Any host can claim a server identifier;
	// one that also sends from it is likelier the real server.
	Corroborated bool `json:"-"`
	// KnownAddress is true for a rogue that offers as a known server without
	// having its hardware address.
	KnownAddress bool `json:"-"`
	// Shared is true for each device of a [SharedAddress].
	Shared bool `json:"-"`
}

// RogueDetectorConfig holds configuration for rogue DHCP detection.
type RogueDetectorConfig struct {
	Interface        string        // Network interface to monitor
	KnownServers     []KnownServer // Authorized DHCP servers
	AlertOnDetection bool          // Whether a rogue server is reported to the listener
}

// RogueListener is told when an unauthorized server starts offering and when
// it stops: no offer from it for the detector's quiet window, it was
// authorized, or alerting was turned off. OnSharedAddresses gets every shared
// address each time one is added, changes or goes. It is called without the detector's
// lock held, from the capture goroutine or from the caller of
// UpdateKnownServers and SetAlertOnDetection. It must not call Stop or
// SetInterface, which wait for the capture to end.
type RogueListener interface {
	OnRogueDetected(server RogueServer)
	OnRogueResolved(server RogueServer)
	OnSharedAddresses(shared []SharedAddress)
}

// RogueDetector monitors for unauthorized DHCP servers on the network.
type RogueDetector struct {
	lifecycle       sync.Mutex // held by Start, Stop and SetInterface, taken before mu
	mu              sync.RWMutex
	config          *RogueDetectorConfig
	running         bool
	opener          capture.Opener
	handle          capture.Handle
	cancel          context.CancelFunc
	captureDone     chan struct{}
	detectedServers map[device]*RogueServer
	knownDevices    map[string]map[string]bool // by address, hardware addresses, empty for any
	listener        RogueListener
	// quiet is how long a server may go without an offer before it counts as
	// no longer offering. Offers are seen only when a client asks, so the
	// default is the expiry window rather than anything shorter.
	quiet time.Duration
	// reported holds the rogue servers the listener was last told about, as they
	// were then, and those Restore carried over a restart.
	reported map[device]RogueServer
	// shared holds the shared addresses the listener was last told about, and
	// those Restore carried over.
	shared  map[string]SharedAddress
	failure error // of the last start, nil if it worked
}

// NewRogueDetector creates a new rogue DHCP server detector.
// The Interface field in config must be set - no hardcoded defaults are used (#572).
// opts inject optional dependencies such as the live-capture Opener (WithCapture);
// the default is the CGO-free no-op.
func NewRogueDetector(config *RogueDetectorConfig, opts ...Option) *RogueDetector {
	if config == nil {
		config = &RogueDetectorConfig{
			Interface:        "", // Must be set by caller - no hardcoded defaults
			KnownServers:     []KnownServer{},
			AlertOnDetection: true,
		}
	}

	cfg := resolveOptions(opts...)
	return &RogueDetector{
		config:          config,
		opener:          cfg.opener,
		detectedServers: make(map[device]*RogueServer),
		knownDevices:    knownDevices(config.KnownServers),
		quiet:           cfg.quiet,
		reported:        make(map[device]RogueServer),
		shared:          make(map[string]SharedAddress),
	}
}

// knownDevices indexes servers. A hardware address that cannot be read stays in
// the index as written: it matches no device, and does not open the entry to all.
func knownDevices(servers []KnownServer) map[string]map[string]bool {
	known := make(map[string]map[string]bool, len(servers))
	for _, server := range servers {
		macs := make(map[string]bool, len(server.HardwareAddresses))
		for _, mac := range server.HardwareAddresses {
			if hw, err := net.ParseMAC(mac); err == nil {
				mac = hw.String()
			}
			macs[mac] = true
		}
		known[server.Address] = macs
	}
	return known
}

// judge sets what the list of known servers says about server. Caller must hold rd.mu.
func (rd *RogueDetector) judge(server *RogueServer) {
	macs, known := rd.knownDevices[server.IP]
	server.IsAuthorized = known && (len(macs) == 0 || macs[server.MAC])
	server.KnownAddress = known && !server.IsAuthorized
}

// SetListener registers the listener told about rogue servers starting and
// stopping. Servers already reported stay reported.
func (rd *RogueDetector) SetListener(l RogueListener) {
	rd.mu.Lock()
	defer rd.mu.Unlock()
	rd.listener = l
}

// Restore carries over the rogue servers that were reported before a restart.
// Each stays reported while it offers, and is reported resolved like any
// other: after a quiet window counted from now, or at once if it has been
// authorized or alerting is off. A shared address stays one in the same way.
// Call it after SetListener.
func (rd *RogueDetector) Restore(rogues []RogueServer, shared []SharedAddress) {
	now := time.Now()
	rd.mu.Lock()
	for _, server := range rogues {
		server.FirstSeen, server.LastSeen = now, now
		rd.reported[device{server.IP, server.MAC}] = server
	}
	for _, address := range shared {
		address.since = now
		rd.shared[address.IP] = address
	}
	rd.reconcileLocked(now)()
}

// Start begins monitoring for DHCP OFFER packets.
// Requires CAP_NET_RAW capability or root privileges.
func (rd *RogueDetector) Start() error {
	rd.lifecycle.Lock()
	defer rd.lifecycle.Unlock()
	return rd.start()
}

// start is Start for a caller that holds rd.lifecycle.
func (rd *RogueDetector) start() (err error) {
	rd.mu.Lock()
	defer rd.mu.Unlock()
	if rd.running {
		return errors.New("rogue detector already running")
	}
	defer func() { rd.failure = err }()

	// Open pcap handle for DHCP traffic (UDP ports 67/68)
	// Use snapshot length of roguePcapSnapshotLen bytes (enough for DHCP packets)
	// Set promiscuous mode to false (we only need broadcast packets)
	// Set timeout to roguePcapTimeout for responsive shutdown
	handle, err := rd.opener.OpenLive(rd.config.Interface, roguePcapSnapshotLen, false, roguePcapTimeout)
	if err != nil {
		return fmt.Errorf("failed to open pcap: %w (requires CAP_NET_RAW or root)", err)
	}

	// Set BPF filter to capture only DHCP OFFER packets
	// Port 67 is DHCP server, port 68 is DHCP client
	// We want to see OFFER packets (server -> client on port 68)
	filter := "udp and (port 67 or port 68)"
	if filterErr := handle.SetBPFFilter(filter); filterErr != nil {
		handle.Close()
		return fmt.Errorf("failed to set BPF filter: %w", filterErr)
	}

	rd.handle = handle
	rd.running = true

	// Create cancellable context for graceful shutdown
	ctx, cancel := context.WithCancel(context.Background())
	rd.cancel = cancel

	// Start packet capture goroutine
	rd.captureDone = make(chan struct{})
	go rd.capturePackets(ctx, handle, handle.LinkType(), rd.captureDone)

	logging.GetLogger().Info("Rogue DHCP detector started", "interface", rd.config.Interface)
	return nil
}

// Stop stops the rogue detector.
func (rd *RogueDetector) Stop() error {
	rd.lifecycle.Lock()
	defer rd.lifecycle.Unlock()
	rd.stop()
	return nil
}

// stop is Stop for a caller that holds rd.lifecycle. It reports whether the detector ran.
func (rd *RogueDetector) stop() bool {
	rd.mu.Lock()
	if !rd.running {
		rd.mu.Unlock()
		return false
	}
	captureDone := rd.captureDone
	rd.endLocked()
	rd.mu.Unlock()

	// Without the lock, which the capture takes to record a server.
	waitForCapture(captureDone)
	logging.GetLogger().Info("Rogue DHCP detector stopped")
	return true
}

// endLocked tells the capture to end. The caller holds rd.mu, and the detector runs.
func (rd *RogueDetector) endLocked() {
	rd.running = false
	rd.cancel()
	rd.cancel = nil
	rd.handle.Close()
	rd.handle = nil
}

// IsRunning returns whether the detector is currently running.
func (rd *RogueDetector) IsRunning() bool {
	rd.mu.RLock()
	defer rd.mu.RUnlock()
	return rd.running
}

// Failure returns why the last start did not work, or nil if it did.
func (rd *RogueDetector) Failure() error {
	rd.mu.RLock()
	defer rd.mu.RUnlock()
	return rd.failure
}

// capturePackets reads from handle until it is stopped. If the capture ends by itself, the
// detector no longer runs.
func (rd *RogueDetector) capturePackets(
	ctx context.Context, handle capture.Handle, linkType layers.LinkType, done chan<- struct{},
) {
	defer close(done)
	defer func() {
		rd.mu.Lock()
		defer rd.mu.Unlock()
		if rd.handle == handle {
			rd.endLocked()
			logging.GetLogger().WarnContext(ctx, "Rogue DHCP detector capture loop exited unexpectedly")
		}
	}()

	packetSource := gopacket.NewPacketSource(handle, linkType)
	quietTick := time.NewTicker(min(rd.quiet/quietChecks, maxQuietTick))
	defer quietTick.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case packet, ok := <-packetSource.Packets():
			if !ok {
				return
			}
			rd.processPacket(packet)
		case now := <-quietTick.C:
			rd.reconcile(now)
		}
	}
}

// processPacket analyzes a captured packet for DHCP OFFER messages.
func (rd *RogueDetector) processPacket(packet gopacket.Packet) {
	dhcp := rd.extractDHCPOffer(packet)
	if dhcp == nil {
		return
	}

	serverIP, serverMAC := rd.extractServerInfo(packet, dhcp)
	if serverIP == "" {
		return
	}

	rd.recordDetectedServer(serverIP, serverMAC, serverIP == rd.extractSourceIP(packet))
}

// extractDHCPOffer extracts the DHCP layer if the packet is a DHCP OFFER.
// Returns nil if the packet is not a valid DHCP OFFER.
func (rd *RogueDetector) extractDHCPOffer(packet gopacket.Packet) *layers.DHCPv4 {
	dhcpLayer := packet.Layer(layers.LayerTypeDHCPv4)
	if dhcpLayer == nil {
		return nil
	}

	dhcp, ok := dhcpLayer.(*layers.DHCPv4)
	if !ok {
		return nil
	}

	// We only care about DHCP OFFER packets (replies with message type OFFER)
	if dhcp.Operation != layers.DHCPOpReply {
		return nil
	}

	messageType := rd.getDHCPMessageType(dhcp)
	if messageType != layers.DHCPMsgTypeOffer {
		return nil
	}

	return dhcp
}

// extractServerInfo extracts the server IP and MAC address from a DHCP packet.
// Returns empty strings if the information cannot be extracted.
func (rd *RogueDetector) extractServerInfo(
	packet gopacket.Packet,
	dhcp *layers.DHCPv4,
) (string, string) {
	// Try to get server identifier from DHCP options first
	serverIP := rd.getServerIdentifier(dhcp)
	if serverIP == "" {
		// Fallback to source IP if server identifier not found
		serverIP = rd.extractSourceIP(packet)
	}

	serverMAC := rd.extractSourceMAC(packet)
	return serverIP, serverMAC
}

// extractSourceIP extracts the source IP address from the packet's IPv4 layer.
func (rd *RogueDetector) extractSourceIP(packet gopacket.Packet) string {
	ipLayer := packet.Layer(layers.LayerTypeIPv4)
	if ipLayer == nil {
		return ""
	}

	ip, ok := ipLayer.(*layers.IPv4)
	if !ok {
		return ""
	}

	return ip.SrcIP.String()
}

// extractSourceMAC extracts the source MAC address from the packet's Ethernet layer.
func (rd *RogueDetector) extractSourceMAC(packet gopacket.Packet) string {
	ethLayer := packet.Layer(layers.LayerTypeEthernet)
	if ethLayer == nil {
		return ""
	}

	eth, ok := ethLayer.(*layers.Ethernet)
	if !ok {
		return ""
	}

	return eth.SrcMAC.String()
}

// recordDetectedServer records a detected DHCP server, handling both new
// servers and updates to existing ones, and reports a server that became a
// rogue. Caller must not hold rd.mu.
func (rd *RogueDetector) recordDetectedServer(serverIP, serverMAC string, corroborated bool) {
	rd.mu.Lock()
	now := time.Now()
	rd.pruneExpiredServers(now)

	key := device{serverIP, serverMAC}
	server, exists := rd.detectedServers[key]
	if !exists {
		rd.addNewServer(key, now)
		server = rd.detectedServers[key]
	} else {
		server.LastSeen = now
		server.OfferCount++
	}
	if server != nil && corroborated {
		server.Corroborated = true
	}
	rd.reconcileLocked(now)()
}

// reconcile reports the rogue servers that started or stopped offering as of
// now. Caller must not hold rd.mu.
func (rd *RogueDetector) reconcile(now time.Time) {
	rd.mu.Lock()
	rd.reconcileLocked(now)()
}

// reconcileLocked compares the servers that are rogues as of now, and the shared
// addresses, with the ones last reported, records the difference, unlocks rd.mu, and returns the
// call that tells the listener. The listener writes alerts, so it never runs
// under the lock. Caller must hold rd.mu.Lock().
func (rd *RogueDetector) reconcileLocked(now time.Time) func() {
	var detected, resolved []RogueServer
	for key, server := range rd.detectedServers {
		if _, reported := rd.reported[key]; !reported && rd.offeringRogue(server, now) {
			rd.reported[key] = *server
			detected = append(detected, *server)
		}
	}
	for key, last := range rd.reported {
		if server, tracked := rd.detectedServers[key]; tracked {
			last = *server
		} else {
			rd.judge(&last)
		}
		if rd.offeringRogue(&last, now) {
			continue
		}
		delete(rd.reported, key)
		resolved = append(resolved, last)
	}
	shared, sharedChanged := rd.reconcileShared(now)
	listener := rd.listener
	rd.mu.Unlock()
	return func() {
		if listener == nil {
			return
		}
		for _, server := range detected {
			listener.OnRogueDetected(server)
		}
		for _, server := range resolved {
			listener.OnRogueResolved(server)
		}
		if sharedChanged {
			listener.OnSharedAddresses(shared)
		}
	}
}

// reconcileShared brings rd.shared up to now and returns it, and whether it
// changed. Caller must hold rd.mu.Lock().
func (rd *RogueDetector) reconcileShared(now time.Time) ([]SharedAddress, bool) {
	devices := make(map[string][]*RogueServer)
	for _, server := range rd.detectedServers {
		if rd.anyDevice(server.IP) && now.Sub(server.LastSeen) <= rd.quiet {
			devices[server.IP] = append(devices[server.IP], server)
		}
	}
	changed := false
	for ip, servers := range devices {
		if len(servers) < 2 || !rd.config.AlertOnDetection {
			continue
		}
		slices.SortFunc(servers, func(a, b *RogueServer) int { return b.LastSeen.Compare(a.LastSeen) })
		next := SharedAddress{IP: ip, since: servers[1].LastSeen}
		for _, server := range servers {
			next.MACs = append(next.MACs, server.MAC)
		}
		slices.Sort(next.MACs)
		changed = changed || !slices.Equal(rd.shared[ip].MACs, next.MACs)
		rd.shared[ip] = next
	}
	for ip, address := range rd.shared {
		if !rd.config.AlertOnDetection || !rd.anyDevice(ip) || now.Sub(address.since) > rd.quiet {
			delete(rd.shared, ip)
			changed = true
		}
	}
	shared := slices.Collect(maps.Values(rd.shared))
	slices.SortFunc(shared, func(a, b SharedAddress) int { return strings.Compare(a.IP, b.IP) })
	return shared, changed
}

// anyDevice reports whether ip is a known server listed without a hardware
// address. Caller must hold rd.mu.
func (rd *RogueDetector) anyDevice(ip string) bool {
	macs, known := rd.knownDevices[ip]
	return known && len(macs) == 0
}

// offeringRogue reports whether server is an unauthorized server that offered
// within the quiet window while alerting is on. Caller must hold rd.mu.
func (rd *RogueDetector) offeringRogue(server *RogueServer, now time.Time) bool {
	return rd.config.AlertOnDetection && !server.IsAuthorized && now.Sub(server.LastSeen) <= rd.quiet
}

// pruneExpiredServers removes servers not seen within the expiry window.
// Fixes #907: Prevents unbounded growth of detected servers map.
// Caller must hold rd.mu.Lock().
func (rd *RogueDetector) pruneExpiredServers(now time.Time) {
	if len(rd.detectedServers) <= maxDetectedServers/2 {
		return
	}

	for key, srv := range rd.detectedServers {
		if now.Sub(srv.LastSeen) > serverExpiry {
			delete(rd.detectedServers, key)
		}
	}
}

// addNewServer adds a newly detected DHCP server to the tracking map.
// Fixes #907: Enforces hard limit on tracked servers.
// Caller must hold rd.mu.Lock().
func (rd *RogueDetector) addNewServer(key device, now time.Time) {
	// Hard limit - don't add more servers if at capacity
	if len(rd.detectedServers) >= maxDetectedServers {
		logging.GetLogger().
			Warn("Detected servers limit reached, skipping new server", "ip", key.ip)
		return
	}

	server := &RogueServer{IP: key.ip, MAC: key.mac, FirstSeen: now, LastSeen: now, OfferCount: 1}
	rd.judge(server)
	// A device on the list is kept however many others offer as it.
	listed := rd.knownDevices[key.ip][key.mac]
	if !listed && !rd.roomForDevice(key.ip, now) {
		return
	}
	rd.detectedServers[key] = server

	if !server.IsAuthorized && rd.config.AlertOnDetection {
		logging.GetLogger().Warn("Rogue DHCP server detected", "ip", key.ip, "mac", key.mac)
	}
}

// roomForDevice reports whether another device that is not on the list can be
// kept for ip. With all places taken it frees that of the one quiet longest, once
// it is past the quiet window. Caller must hold rd.mu.Lock().
func (rd *RogueDetector) roomForDevice(ip string, now time.Time) bool {
	devices, oldest := 0, device{}
	for key, server := range rd.detectedServers {
		if key.ip != ip || rd.knownDevices[ip][key.mac] {
			continue
		}
		if devices == 0 || server.LastSeen.Before(rd.detectedServers[oldest].LastSeen) {
			oldest = key
		}
		devices++
	}
	if devices < MaxServerDevices {
		return true
	}
	if now.Sub(rd.detectedServers[oldest].LastSeen) <= rd.quiet {
		return false
	}
	delete(rd.detectedServers, oldest)
	return true
}

// getDHCPMessageType extracts the DHCP message type from options.
func (rd *RogueDetector) getDHCPMessageType(dhcp *layers.DHCPv4) layers.DHCPMsgType {
	for _, option := range dhcp.Options {
		if option.Type == layers.DHCPOptMessageType && len(option.Data) == 1 {
			return layers.DHCPMsgType(option.Data[0])
		}
	}
	return 0
}

// getServerIdentifier extracts the DHCP server identifier from options.
func (rd *RogueDetector) getServerIdentifier(dhcp *layers.DHCPv4) string {
	for _, option := range dhcp.Options {
		if option.Type == layers.DHCPOptServerID && len(option.Data) == 4 {
			return net.IP(option.Data).String()
		}
	}
	return ""
}

// GetDetectedServers returns all detected DHCP servers.
func (rd *RogueDetector) GetDetectedServers() []*RogueServer {
	rd.mu.RLock()
	defer rd.mu.RUnlock()

	servers := make([]*RogueServer, 0, len(rd.detectedServers))
	devices := make(map[string]int)
	for key := range rd.detectedServers {
		devices[key.ip]++
	}
	for _, server := range rd.detectedServers {
		// Create a copy to avoid race conditions
		serverCopy := *server
		serverCopy.Shared = rd.anyDevice(server.IP) && devices[server.IP] > 1
		servers = append(servers, &serverCopy)
	}

	return servers
}

// GetRogueServers returns only unauthorized (rogue) DHCP servers.
func (rd *RogueDetector) GetRogueServers() []*RogueServer {
	rd.mu.RLock()
	defer rd.mu.RUnlock()

	rogues := make([]*RogueServer, 0)
	for _, server := range rd.detectedServers {
		if !server.IsAuthorized {
			serverCopy := *server
			rogues = append(rogues, &serverCopy)
		}
	}

	return rogues
}

// UpdateKnownServers updates the list of authorized DHCP servers, resolving a
// rogue the list now authorizes and reporting a server it no longer does.
func (rd *RogueDetector) UpdateKnownServers(servers []KnownServer) {
	rd.mu.Lock()
	defer func() { rd.reconcileLocked(time.Now())() }()

	rd.knownDevices = knownDevices(servers)
	for _, server := range rd.detectedServers {
		rd.judge(server)
	}

	rd.config.KnownServers = servers
}

// SetAlertOnDetection turns reporting of rogue servers on or off. Turning it
// off resolves every rogue reported so far.
func (rd *RogueDetector) SetAlertOnDetection(on bool) {
	rd.mu.Lock()
	rd.config.AlertOnDetection = on
	rd.reconcileLocked(time.Now())()
}

// SetInterface changes the monitored network interface.
// If the detector is running, it will be stopped and restarted on the new interface.
// This ensures rogue DHCP detection continues on the correct network segment (fixes #838).
func (rd *RogueDetector) SetInterface(iface string) error {
	rd.lifecycle.Lock()
	defer rd.lifecycle.Unlock()
	wasRunning := rd.stop()

	rd.mu.Lock()
	if rd.config.Interface == iface {
		rd.mu.Unlock()
	} else {
		rd.config.Interface = iface
		rd.forgetLocked()()
	}

	if wasRunning {
		if err := rd.start(); err != nil {
			return fmt.Errorf("failed to restart on new interface: %w", err)
		}
	}
	return nil
}

// forgetLocked drops what the detector found on the interface it leaves: nothing
// there can be seen to end any more, and the same address on the next one is
// another network's server. It unlocks rd.mu and returns the call that tells the
// listener. Caller must hold rd.mu.Lock().
func (rd *RogueDetector) forgetLocked() func() {
	resolved := slices.Collect(maps.Values(rd.reported))
	wasShared := len(rd.shared) > 0
	clear(rd.detectedServers)
	clear(rd.reported)
	clear(rd.shared)
	listener := rd.listener
	rd.mu.Unlock()
	return func() {
		if listener == nil {
			return
		}
		for _, server := range resolved {
			listener.OnRogueResolved(server)
		}
		if wasShared {
			listener.OnSharedAddresses(nil)
		}
	}
}

// GetConfig returns the current detector configuration.
func (rd *RogueDetector) GetConfig() *RogueDetectorConfig {
	rd.mu.RLock()
	defer rd.mu.RUnlock()

	// Return a copy to prevent external modification
	configCopy := *rd.config
	configCopy.KnownServers = make([]KnownServer, len(rd.config.KnownServers))
	for i, server := range rd.config.KnownServers {
		server.HardwareAddresses = slices.Clone(server.HardwareAddresses)
		configCopy.KnownServers[i] = server
	}

	return &configCopy
}
