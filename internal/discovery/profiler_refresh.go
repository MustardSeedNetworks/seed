package discovery

import (
	"context"
	"sync"

	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// ipMIBRefreshConcurrency bounds the IP-MIB walks one refresh runs at once.
const ipMIBRefreshConcurrency = 8

// RefreshIPAddresses walks IP-MIB's address table again on every device that is
// there now and whose SNMP data holds an answer, with the credential that
// answered. Profiling reads it once and QueueProfile skips a profiled device, so
// without this a mask changed at runtime would never be flagged, and a fixed one
// never resolved. Only the address table is walked: it is what changes and what
// the bad-mask check reads.
//
// A device that does not answer, or answers with no addresses, keeps the ones
// it last reported. Reading a failed walk as an empty table would resolve its
// problems though nothing was fixed.
func (p *DeviceProfiler) RefreshIPAddresses(ctx context.Context) {
	if p.ipAddresses == nil {
		return
	}
	p.mu.RLock()
	answered := make(map[string]*SNMPFullData, len(p.snmpData))
	for ip, data := range p.snmpData {
		if data.System != nil {
			answered[ip] = data
		}
	}
	p.mu.RUnlock()

	sem := make(chan struct{}, ipMIBRefreshConcurrency)
	var wg sync.WaitGroup
	for ip, data := range answered {
		wg.Go(func() {
			sem <- struct{}{}
			defer func() { <-sem }()
			p.Ask(ctx, ip, func(ctx context.Context) { p.refreshIPAddresses(ctx, ip, data) })
		})
	}
	wg.Wait()
}

func (p *DeviceProfiler) refreshIPAddresses(ctx context.Context, ip string, data *SNMPFullData) {
	addrs, err := p.ipAddresses(ctx, ip, data.Credential)
	if err != nil || len(addrs) == 0 {
		logging.GetLogger().DebugContext(ctx, "IP-MIB refresh kept the last addresses",
			"ip", ip, "error", err)
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.snmpData[ip] != data {
		return // forgotten or read again meanwhile
	}
	// Replaced, not changed in place: devices already handed out hold the
	// old record, and readers of it take no lock.
	updated := *data
	updated.IPAddresses = addrs
	p.snmpData[ip] = &updated
}
