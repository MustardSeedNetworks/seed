package enumerate

import (
	"context"
	"net"
	"slices"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/discovery"
	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// The gateway is looked for once a second for a while, until it is found, and again after
// each pause. It is asked once a minute at most, and only while its MAC is not known.
const (
	gatewayLooks = 10
	gatewayPoll  = time.Second
	gatewayPause = 50 * time.Second
	gatewayAsk   = time.Minute
)

// gatewayMisses is how many sweeps in a row may miss the gateway and still belong to its
// network.
const gatewayMisses = 2

// FollowNetwork finds out which network the interface leads to, now and whenever it may
// have changed, and calls onChange then. It does not wait for a sweep, and asks nobody but
// the gateway. A change without a loss of the link, such as another VLAN at the switch
// port, shows once the system has another range, gateway or MAC of the gateway.
func (d *DeviceDiscovery) FollowNetwork(onChange func()) {
	d.mu.Lock()
	d.onHere = onChange
	d.mu.Unlock()
	d.locate()
}

// StopFollowing ends FollowNetwork, and closes the socket over which it may have asked the
// gateway. Stop closes that only if discovery runs.
func (d *DeviceDiscovery) StopFollowing() {
	d.mu.Lock()
	d.onHere = nil
	d.leaveHere()
	d.mu.Unlock()
	d.locators.Wait()
	_ = d.arpScanner.Close()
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
	if d.undecided || d.here.GatewayMAC == "" || d.here != d.sweptHere {
		return discovery.DeviceNetwork{}
	}
	return d.here
}

// setHere takes in what is known about the network now. Must be called with mu held.
func (d *DeviceDiscovery) setHere(here discovery.DeviceNetwork) {
	if d.here == here {
		return
	}
	if before := d.here; before.Prefix != "" && (before.Prefix != here.Prefix || before.GatewayMAC != "") {
		d.hereSince = time.Now()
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
	d.hereSince = time.Now()
}

// gatewayHere is the MAC of the gateway for a sweep that began at began and did not hear
// it for sure. It is the one heard a short time before, or "" if another may be there now,
// or if the MAC does not tell the site. Must be called with mu held.
func (d *DeviceDiscovery) gatewayHere(networks sweepNetworks, gateway string, began time.Time) string {
	mac := d.here.GatewayMAC
	claimed := networks.listed == "" || networks.listed == mac
	if d.contested(gateway) {
		claimed = slices.Contains(d.conflicts[gateway], mac)
	}
	if !claimed || d.here.Prefix != networks.own || d.gatewayMissed > gatewayMisses || d.hereSince.After(began) ||
		mac == discovery.NoGateway || discovery.SharedGateway(mac) {
		return ""
	}
	return mac
}

// missedGateway reports whether a sweep could not tell the network, but the next one may:
// the network has a gateway whose MAC tells the site and can be read. Must be called with
// mu held.
func (d *DeviceDiscovery) missedGateway(networks sweepNetworks) bool {
	mac := d.here.GatewayMAC
	return networks.gatewayMAC == "" && !networks.blind && mac != discovery.NoGateway &&
		!discovery.SharedGateway(mac) && !discovery.SharedGateway(networks.router)
}

// locate looks for the network in the background if somebody follows it, and goes on to
// look whether it is another one.
func (d *DeviceDiscovery) locate() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.onHere == nil || d.linkDown() {
		return
	}
	if d.locating != nil {
		d.locating()
	}
	// Not of d.life: a reload ends that, and may turn the sweeps off, but not the polls.
	ctx, cancel := context.WithCancel(context.Background())
	d.locating, d.gatewayAsked = cancel, time.Time{}
	d.locators.Go(func() {
		defer cancel()
		d.arpScanner.awaitAddress(ctx)
		for {
			for look := 0; !d.look(ctx); look++ {
				if look == gatewayLooks {
					d.noteNoGateway(ctx)
					break
				}
				if !pause(ctx, gatewayPoll) {
					return
				}
			}
			if !pause(ctx, gatewayPause) {
				return
			}
		}
	})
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

// look finds out the range of the interface and the MAC of the gateway, as the system has
// them now. It reports whether both are known.
func (d *DeviceDiscovery) look(ctx context.Context) bool {
	prefix := ""
	if subnet, _, err := d.arpScanner.ownSubnet(); err == nil {
		if own, ok := ipv4Prefix(subnet); ok && !own.Addr().IsLinkLocalUnicast() {
			prefix = own.String()
		}
	}
	gateway := net.ParseIP(d.gateway())

	d.mu.Lock()
	if ctx.Err() != nil {
		d.mu.Unlock()
		return true
	}
	if d.here.Prefix != prefix || !d.gatewaySeen.Equal(gateway) {
		d.setHere(discovery.DeviceNetwork{Prefix: prefix})
		if d.gatewaySeen != nil {
			d.hereSince = time.Now()
		}
		d.gatewaySeen, d.gatewayAsked = gateway, time.Time{}
	}
	ask := d.here.GatewayMAC == "" && time.Since(d.gatewayAsked) >= gatewayAsk && d.mayScan() == nil
	if gateway == nil || prefix == "" {
		d.mu.Unlock()
		return false
	}
	if ask {
		d.gatewayAsked = time.Now()
	}
	d.mu.Unlock()

	mac := d.arpScanner.reachableAt(gateway.String(), false)
	if mac == "" && ask {
		mac = d.askGateway(ctx, gateway)
	}

	d.mu.Lock()
	defer d.mu.Unlock()
	if ctx.Err() == nil && mac != "" {
		d.setHere(discovery.DeviceNetwork{Prefix: prefix, GatewayMAC: mac})
		d.gatewayMissed = 0
	}
	return ctx.Err() != nil || d.here.GatewayMAC != ""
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

// askGateway makes the system look for the gateway by a ping, which the gateway need not
// answer itself, and returns its MAC, "" if it is not there.
func (d *DeviceDiscovery) askGateway(ctx context.Context, gateway net.IP) string {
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
