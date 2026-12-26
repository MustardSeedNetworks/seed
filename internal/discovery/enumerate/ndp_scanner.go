//go:build linux || windows

package enumerate

import (
	"errors"
	"sync"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/logging"
)

const ndpScanInterval = 30 * time.Second

// NDPScanner scans for IPv6 neighbors using the kernel's neighbor table.
type NDPScanner struct {
	mu            sync.RWMutex
	interfaceName string
	neighbors     map[string]*NDPNeighbor // key is IPv6 address
	readTable     func(interfaceName string) ([]NDPNeighbor, error)
	running       bool
	stopChan      chan struct{}
	scanNow       chan struct{} // asks the loop for a scan before the next tick
}

// NewNDPScanner creates a new IPv6 NDP scanner.
func NewNDPScanner(interfaceName string) *NDPScanner {
	return &NDPScanner{
		interfaceName: interfaceName,
		neighbors:     make(map[string]*NDPNeighbor),
		readTable:     readNeighborTable,
		scanNow:       make(chan struct{}, 1),
	}
}

// Start begins periodic scanning of the IPv6 neighbor table.
func (ns *NDPScanner) Start() error {
	ns.mu.Lock()
	defer ns.mu.Unlock()

	if ns.running {
		return errors.New("NDP scanner already running")
	}

	ns.running = true
	ns.stopChan = make(chan struct{})

	// Start background scanner. Pass stopChan as a parameter so the
	// goroutine operates on its captured copy and doesn't race with a
	// future Start replacing ns.stopChan.
	go ns.scanLoop(ns.stopChan)

	logging.GetLogger().Info("IPv6 NDP scanner started", "interface", ns.interfaceName)
	return nil
}

// Stop stops the NDP scanner.
func (ns *NDPScanner) Stop() error {
	ns.mu.Lock()
	defer ns.mu.Unlock()

	if !ns.running {
		return nil
	}

	close(ns.stopChan)
	ns.running = false

	logging.GetLogger().Info("IPv6 NDP scanner stopped")
	return nil
}

// SetInterface forgets the neighbors of the interface before and reads those of the
// new one at once.
func (ns *NDPScanner) SetInterface(name string) {
	ns.mu.Lock()
	defer ns.mu.Unlock()

	if name == ns.interfaceName {
		return
	}
	ns.interfaceName = name
	ns.neighbors = make(map[string]*NDPNeighbor)
	select {
	case ns.scanNow <- struct{}{}:
	default: // asked for already
	}
}

// GetNeighbors returns all discovered IPv6 neighbors.
func (ns *NDPScanner) GetNeighbors() map[string]*NDPNeighbor {
	ns.mu.RLock()
	defer ns.mu.RUnlock()

	// Return a copy
	neighbors := make(map[string]*NDPNeighbor, len(ns.neighbors))
	for k, v := range ns.neighbors {
		neighborCopy := *v
		neighbors[k] = &neighborCopy
	}

	return neighbors
}

// scanLoop scans the IPv6 neighbor table periodically and when asked to.
func (ns *NDPScanner) scanLoop(stopChan <-chan struct{}) {
	ticker := time.NewTicker(ndpScanInterval)
	defer ticker.Stop()

	for {
		if err := ns.scanNeighborTable(); err != nil {
			logging.GetLogger().Error("IPv6 neighbor scan error", "error", err)
		}
		select {
		case <-stopChan:
			return
		case <-ns.scanNow:
		case <-ticker.C:
		}
	}
}

// scanNeighborTable reads the kernel's table without holding the lock, and drops what
// it read if the interface has changed meanwhile.
func (ns *NDPScanner) scanNeighborTable() error {
	ns.mu.RLock()
	name := ns.interfaceName
	ns.mu.RUnlock()

	found, err := ns.readTable(name)
	if err != nil {
		return err
	}

	now := time.Now()
	ns.mu.Lock()
	defer ns.mu.Unlock()
	if name != ns.interfaceName {
		return nil
	}

	for i := range found {
		n := &found[i]
		if existing, ok := ns.neighbors[n.IPv6]; ok && n.MAC == "" {
			n.MAC = existing.MAC
		}
		n.LastSeen = now
		ns.neighbors[n.IPv6] = n
	}

	return nil
}
