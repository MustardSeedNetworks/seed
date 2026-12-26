package netif

// Link monitor module provides real-time network interface state tracking, detecting changes
// in link status, speed, duplex, and other physical layer attributes.

import (
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/logging"
	"github.com/MustardSeedNetworks/seed/internal/netif/carrier"
)

// LinkState represents the current link state.
type LinkState int

// Link state constants for interface monitoring.
const (
	LinkStateUnknown LinkState = iota
	LinkStateDown
	LinkStateUp
)

// Link monitor configuration constants.
const (
	// defaultPollIntervalMs is the default polling interval in milliseconds
	// for checking link state changes. 500ms provides responsive detection
	// without excessive CPU usage.
	defaultPollIntervalMs = 500

	// defaultEventBufferSize is the maximum number of link events to retain
	// in history. Keeps memory bounded while providing useful diagnostics.
	defaultEventBufferSize = 100

	// defaultMinCallbackGapMs is the minimum interval in milliseconds between
	// callback invocations to prevent callback storms during rapid state changes.
	defaultMinCallbackGapMs = 100

	// linkCheckPollIntervalMs is the polling interval in milliseconds used when
	// actively waiting for link state changes (e.g., in WaitForLinkUp).
	linkCheckPollIntervalMs = 100
)

func (s LinkState) String() string {
	switch s {
	case LinkStateUp:
		return "up"
	case LinkStateDown:
		return "down"
	case LinkStateUnknown:
		return "unknown"
	}
	return "unknown"
}

// LinkEvent represents a link state change event.
type LinkEvent struct {
	Interface string
	State     LinkState
	Timestamp time.Time
	// Change is higher for each event, also of OnMoved. The callbacks run on their own, so
	// that of an older event can come later. Whoever compares it needs one monitor for good:
	// SetInterface goes on counting, a new monitor starts again.
	Change uint64
}

// LinkStateCallback is called when link state changes.
type LinkStateCallback func(event LinkEvent)

// LinkMonitor watches for link state changes on an interface.
type LinkMonitor struct {
	interfaceName string
	callbacks     []LinkStateCallback
	moved         []LinkStateCallback
	changes       uint64
	seen          sighting // at the last tick
	lastState     LinkState
	read          func(name string) (LinkState, []netip.Prefix, error)
	unreadable    bool // The last read of the state failed
	mu            sync.RWMutex
	stopCh        chan struct{}
	running       bool
	pollInterval  time.Duration
	// History tracking
	history     []LinkEvent
	maxHistory  int
	startTime   time.Time
	since       time.Time // When lastState was first seen
	linkChanges int       // Since startTime
	// Rate limiting for callback goroutines (fixes #857)
	lastCallbackTime time.Time
	minCallbackGap   time.Duration // Minimum time between callback bursts
}

// NewLinkMonitor creates a new link state monitor.
func NewLinkMonitor(interfaceName string) *LinkMonitor {
	return &LinkMonitor{
		interfaceName:  interfaceName,
		callbacks:      make([]LinkStateCallback, 0),
		lastState:      LinkStateUnknown,
		read:           readInterface,
		pollInterval:   defaultPollIntervalMs * time.Millisecond,
		history:        make([]LinkEvent, 0),
		maxHistory:     defaultEventBufferSize,
		startTime:      time.Now(),
		minCallbackGap: defaultMinCallbackGapMs * time.Millisecond,
	}
}

// OnStateChange registers a callback for link state changes.
func (m *LinkMonitor) OnStateChange(callback LinkStateCallback) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.callbacks = append(m.callbacks, callback)
}

// OnMoved registers a callback for signs that the interface may lead to another network
// although its link did not go down.
func (m *LinkMonitor) OnMoved(callback LinkStateCallback) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.moved = append(m.moved, callback)
}

// Start begins monitoring link state.
func (m *LinkMonitor) Start() error {
	m.mu.Lock()
	if m.running {
		m.mu.Unlock()
		return nil
	}
	m.stopCh = make(chan struct{})
	stopCh := m.stopCh
	m.running = true
	m.mu.Unlock()

	// Get initial state
	state := m.checkLinkState()
	m.mu.Lock()
	m.lastState, m.since = state, time.Now()
	m.mu.Unlock()

	// pollLoop reads stopCh as a parameter, not via m.stopCh, so Stop's
	// close-then-reassign cycle on a future Start can't race the read.
	go m.pollLoop(stopCh)
	return nil
}

// Stop stops monitoring.
func (m *LinkMonitor) Stop() {
	m.mu.Lock()
	defer m.mu.Unlock()

	if !m.running {
		return
	}

	close(m.stopCh)
	m.running = false
}

// SetInterface changes the monitored interface. What was counted belongs to the one before.
func (m *LinkMonitor) SetInterface(name string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if name != m.interfaceName {
		m.history, m.linkChanges = nil, 0
		m.startTime = time.Now()
		m.since = m.startTime
	}
	m.interfaceName = name
	m.lastState = LinkStateUnknown
	m.seen = sighting{}
}

// GetState returns the current link state.
func (m *LinkMonitor) GetState() LinkState {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.lastState
}

// IsUp returns true if the link is up.
func (m *LinkMonitor) IsUp() bool {
	return m.GetState() == LinkStateUp
}

// LinkWatch is what a monitor saw of its interface.
type LinkWatch struct {
	State LinkState
	// Since is when State was first seen.
	Since time.Time
	// Changes are the link's since CountedSince.
	Changes      int
	CountedSince time.Time
}

// Watch returns what the monitor saw so far.
func (m *LinkMonitor) Watch() LinkWatch {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return LinkWatch{State: m.lastState, Since: m.since, Changes: m.linkChanges, CountedSince: m.startTime}
}

// stateChangeResult holds the result of processing a link state change.
type stateChangeResult struct {
	event     LinkEvent
	callbacks []LinkStateCallback
}

// pollLoop continuously checks link state. stopCh is a parameter (not read
// from m.stopCh) so the goroutine works on its captured channel.
func (m *LinkMonitor) pollLoop(stopCh <-chan struct{}) {
	ticker := time.NewTicker(m.pollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-stopCh:
			return
		case <-ticker.C:
			m.handlePollTick()
		}
	}
}

// handlePollTick processes a single poll tick, checking for state changes.
func (m *LinkMonitor) handlePollTick() {
	newState, moved := m.look()

	result, changed := m.processStateChange(newState)
	if !changed {
		if moved {
			m.notifyMoved()
		}
		return
	}

	m.notifyCallbacks(result.event, result.callbacks)
}

// processStateChange handles state transition logic under lock.
// Returns the result and whether a state change occurred. A state that could not be read
// is none. One that comes too soon after the one before is left to the next tick, so that
// the last one is always reported.
func (m *LinkMonitor) processStateChange(newState LinkState) (stateChangeResult, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if newState == LinkStateUnknown || newState == m.lastState || !m.checkAndUpdateRateLimit() {
		return stateChangeResult{}, false
	}

	m.changes++

	event := LinkEvent{
		Interface: m.interfaceName,
		State:     newState,
		Timestamp: time.Now(),
		Change:    m.changes,
	}

	// The first look at an interface is no change of its link.
	if m.lastState != LinkStateUnknown {
		m.linkChanges++
		m.recordEvent(event)
	}
	m.lastState, m.since = newState, event.Timestamp

	callbacks := make([]LinkStateCallback, len(m.callbacks))
	copy(callbacks, m.callbacks)

	return stateChangeResult{event: event, callbacks: callbacks}, true
}

// recordEvent adds an event to history, maintaining max size.
// Must be called with mu held.
func (m *LinkMonitor) recordEvent(event LinkEvent) {
	m.history = append(m.history, event)
	if len(m.history) > m.maxHistory {
		m.history = m.history[1:]
	}
}

// checkAndUpdateRateLimit checks if callbacks should be notified based on rate limiting.
// Returns true if notification is allowed, and updates the last callback time.
// Must be called with mu held.
func (m *LinkMonitor) checkAndUpdateRateLimit() bool {
	now := time.Now()
	if now.Sub(m.lastCallbackTime) < m.minCallbackGap {
		return false
	}
	m.lastCallbackTime = now
	return true
}

// notifyCallbacks invokes all callbacks asynchronously with panic recovery.
func (m *LinkMonitor) notifyCallbacks(event LinkEvent, callbacks []LinkStateCallback) {
	for _, cb := range callbacks {
		go m.safeInvokeCallback(cb, event)
	}
}

// safeInvokeCallback invokes a callback with panic recovery (fixes #790).
// The recover stays local rather than under supervise: each callback is a
// one-shot goroutine with nothing to restart.
func (m *LinkMonitor) safeInvokeCallback(callback LinkStateCallback, event LinkEvent) {
	defer func() {
		if r := recover(); r != nil {
			logging.GetLogger().Error("Panic in link monitor callback",
				"panic", r,
				"interface", event.Interface,
				"state", event.State.String(),
				"stack", string(debug.Stack()))
		}
	}()
	callback(event)
}

// checkLinkState reads the current link state from the system. An interface that is
// switched off or gone has no link.
func (m *LinkMonitor) checkLinkState() LinkState {
	m.mu.RLock()
	name := m.interfaceName
	m.mu.RUnlock()
	state, _, err := m.read(name)
	m.noteUnreadable(name, err)
	return state
}

// readInterface has the state of the link and, if the interface is up, its networks. It
// asks for the interfaces once, as this is done at every tick.
func readInterface(name string) (LinkState, []netip.Prefix, error) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return LinkStateUnknown, nil, err
	}
	i := slices.IndexFunc(ifaces, func(iface net.Interface) bool { return iface.Name == name })
	if i < 0 || ifaces[i].Flags&net.FlagUp == 0 {
		return LinkStateDown, nil, nil
	}
	addrs, err := ifaces[i].Addrs()
	if err != nil {
		return LinkStateUnknown, nil, err
	}
	state := LinkStateDown
	if runtime.GOOS == "linux" {
		state, err = linkStateLinux(name)
	} else if carrier.Present(ifaces[i]) {
		state = LinkStateUp
	}
	return state, networksOf(addrs), err
}

// linkStateLinux reads carrier state from sysfs.
func linkStateLinux(name string) (LinkState, error) {
	data, err := os.ReadFile(filepath.Join(string(os.PathSeparator), "sys", "class", "net", name, "carrier"))
	if err != nil {
		return LinkStateUnknown, err
	}
	if strings.TrimSpace(string(data)) == "1" {
		return LinkStateUp, nil
	}
	return LinkStateDown, nil
}

// noteUnreadable logs once that the link state cannot be read, until it can be again.
func (m *LinkMonitor) noteUnreadable(name string, err error) {
	m.mu.Lock()
	first := err != nil && !m.unreadable
	m.unreadable = err != nil
	m.mu.Unlock()
	if first {
		logging.GetLogger().Warn("The state of the link cannot be read", "interface", name, "error", err)
	}
}

// GetHistory returns the recent link state change events.
func (m *LinkMonitor) GetHistory() []LinkEvent {
	m.mu.RLock()
	defer m.mu.RUnlock()
	result := make([]LinkEvent, len(m.history))
	copy(result, m.history)
	return result
}

// GetFlapCount24h returns the number of link state changes in the last 24 hours.
func (m *LinkMonitor) GetFlapCount24h() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	cutoff := time.Now().Add(-24 * time.Hour)
	count := 0
	for _, event := range m.history {
		if event.Timestamp.After(cutoff) {
			count++
		}
	}
	return count
}

// GetUptime returns how long the monitor has been running.
func (m *LinkMonitor) GetUptime() time.Duration {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return time.Since(m.startTime)
}

// WaitForLinkUp blocks until link comes up or timeout.
func (m *LinkMonitor) WaitForLinkUp(timeout time.Duration) bool {
	if m.IsUp() {
		return true
	}

	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if m.checkLinkState() == LinkStateUp {
			return true
		}
		time.Sleep(linkCheckPollIntervalMs * time.Millisecond)
	}
	return false
}
