package enumerate

import (
	"context"
	"net"
	"time"
)

const (
	// pingTimeout is how long an address has to answer, so a sweep of quiet addresses
	// takes this long for every pingSweepWorkers of them.
	pingTimeout = time.Second
	// afterSweepTime is for what follows the pings: the ARP table settles, silent
	// addresses are asked over SNMP and names are looked up.
	afterSweepTime = time.Minute
	// scanTimeMax bounds a scan of any number of networks. What is left has its turn in
	// the next one.
	scanTimeMax = 5 * time.Minute
	// afterSweepShare is the part of a short limit that is kept for what follows the pings.
	afterSweepShare = 3
)

// scanTime is how long a scan may take: what the operator allows, or else what the
// networks need if nobody in them answers.
func (s *ARPScanner) scanTime(subnet *net.IPNet, targets []*net.IPNet) time.Duration {
	s.mu.RLock()
	limit := s.scanLimit
	s.mu.RUnlock()
	if limit != nil {
		if allowed := limit(); allowed > 0 {
			return allowed
		}
	}
	needed := afterSweepTime + s.sweepTime(subnet)
	for _, target := range targets {
		needed += s.sweepTime(target)
	}
	return min(needed, scanTimeMax)
}

// sweepTime is how long the pings to subnet take if nobody answers. A second more is for
// opening the socket and a slow computer.
func (s *ARPScanner) sweepTime(subnet *net.IPNet) time.Duration {
	hosts := hostsIn(subnet)
	if hosts > hostsPerSubnet24 { // planSweep takes this many /24s of a wide one
		hosts = min(hosts, max(1, (s.GetMaxHostsPerSubnet()+roundUpAdjust)/hostsPerSubnet24)*hostsPerSubnet24)
	}
	rounds := (hosts + pingSweepWorkers - 1) / pingSweepWorkers
	return time.Duration(rounds)*pingTimeout + time.Second
}

// forPings is ctx for the pings alone. It ends before ctx does, so that a scan with more
// networks than time still gets to the devices that ignore ping.
func forPings(ctx context.Context) (context.Context, context.CancelFunc) {
	deadline, limited := ctx.Deadline()
	if !limited {
		return context.WithCancel(ctx)
	}
	return context.WithDeadline(ctx, deadline.Add(-min(afterSweepTime, time.Until(deadline)/afterSweepShare)))
}

// SetScanLimit sets where the operator's limit for a scan is read. 0 is no limit.
func (d *DeviceDiscovery) SetScanLimit(limit func() time.Duration) {
	d.arpScanner.mu.Lock()
	defer d.arpScanner.mu.Unlock()
	d.arpScanner.scanLimit = limit
}
