package enumerate

import (
	"context"
	"net"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/discovery"
	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// The gateway is looked for once a second for a while. If it is not found, it is asked
// once more after each pause, and looked for as often again.
const (
	gatewayLooks = 10
	gatewayPoll  = time.Second
	gatewayPause = 50 * time.Second
)

// FollowNetwork finds out which network the interface leads to, now and whenever it may
// have changed, and calls onChange then. It does not wait for a sweep, and asks nobody but
// the gateway.
func (d *DeviceDiscovery) FollowNetwork(onChange func()) {
	d.mu.Lock()
	d.onHere = onChange
	d.mu.Unlock()
	d.locate()
}

// Here is the network that the interface leads to, as far as it is known.
func (d *DeviceDiscovery) Here() discovery.DeviceNetwork {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.here
}

// SweptHere is Here if the last sweep ended on it and the gateway is known, else the zero
// value.
func (d *DeviceDiscovery) SweptHere() discovery.DeviceNetwork {
	d.mu.RLock()
	defer d.mu.RUnlock()
	if d.undecided || d.here.GatewayMAC == "" {
		return discovery.DeviceNetwork{}
	}
	return d.here
}

// setHere takes in what is known about the network now. Must be called with mu held.
func (d *DeviceDiscovery) setHere(here discovery.DeviceNetwork) {
	if d.here == here {
		return
	}
	d.here = here
	if d.onHere != nil {
		go d.onHere()
	}
}

// leaveHere is for an interface that may lead to another network now. Must be called with
// mu held.
func (d *DeviceDiscovery) leaveHere() {
	if d.locating != nil {
		d.locating()
		d.locating = nil
	}
	d.setHere(discovery.DeviceNetwork{})
}

// locate looks for the network in the background if somebody follows it.
func (d *DeviceDiscovery) locate() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.onHere == nil || d.linkDown() {
		return
	}
	if d.locating != nil {
		d.locating()
	}
	ctx, cancel := context.WithCancel(context.Background())
	d.locating = cancel
	go func() {
		defer cancel()
		d.arpScanner.awaitAddress(ctx)
		for first := true; ; first = false {
			for look := range gatewayLooks {
				if d.look(ctx, first || look == 0) || !pause(ctx, gatewayPoll) {
					return
				}
			}
			d.noteNoGateway(ctx)
			if !pause(ctx, gatewayPause) {
				return
			}
		}
	}()
}

// pause waits, and reports false if ctx has ended.
func pause(ctx context.Context, wait time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(wait):
		return true
	}
}

// look finds out the range of the interface and the MAC of the gateway. It reports whether
// there is nothing left to look for.
func (d *DeviceDiscovery) look(ctx context.Context, ask bool) bool {
	var found discovery.DeviceNetwork
	if subnet, _, err := d.arpScanner.ownSubnet(); err == nil {
		if own, ok := ipv4Prefix(subnet); ok && !own.Addr().IsLinkLocalUnicast() {
			found.Prefix = own.String()
		}
	}
	gateway := net.ParseIP(d.gateway())
	if found.Prefix != "" && gateway != nil {
		found.GatewayMAC = d.gatewayMAC(ctx, gateway, ask)
	}

	d.mu.Lock()
	defer d.mu.Unlock()
	if ctx.Err() != nil {
		return true
	}
	known := d.here // a sweep may have told more
	if known.GatewayMAC == discovery.NoGateway && gateway != nil {
		known.GatewayMAC = "" // it has one now
	}
	d.setHere(found.With(known))
	return d.here.GatewayMAC != "" && d.here.GatewayMAC != discovery.NoGateway
}

// noteNoGateway is for a network in which look has found no gateway for some time.
func (d *DeviceDiscovery) noteNoGateway(ctx context.Context) {
	if d.gateway() != "" {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if ctx.Err() == nil && d.here.Prefix != "" && d.here.GatewayMAC == "" {
		d.setHere(discovery.DeviceNetwork{Prefix: d.here.Prefix, GatewayMAC: discovery.NoGateway})
	}
}

// gatewayMAC reads the MAC from the ARP table, "" if it is not there. If ask is set, a ping
// makes the system look for the gateway, which need not answer the ping itself.
func (d *DeviceDiscovery) gatewayMAC(ctx context.Context, gateway net.IP, ask bool) string {
	mac := d.arpScanner.reachableAt(gateway.String(), false)
	if mac != "" || !ask {
		return mac
	}
	d.mu.RLock()
	refused := d.mayScan()
	d.mu.RUnlock()
	if refused != nil {
		return ""
	}
	results, err := d.arpScanner.echo(ctx, []net.IP{gateway})
	if err != nil {
		logging.GetLogger().DebugContext(ctx, "Cannot ask the gateway", "error", err)
	}
	return d.arpScanner.reachableAt(gateway.String(), len(results) == 1 && results[0].Reachable)
}

// reachableAt is the MAC that the ARP table names for ip, "" if the device may be gone. One
// that has just answered is there whatever the state of its entry.
func (s *ARPScanner) reachableAt(ip string, answered bool) string {
	entries, err := s.readNeighbours()
	if err != nil {
		return ""
	}
	for _, entry := range oneForEachAddress(entries) {
		if entry.IP == ip && (answered || entry.State == neighReachable && !s.leftOver(entry)) {
			return entry.MAC
		}
	}
	return ""
}
