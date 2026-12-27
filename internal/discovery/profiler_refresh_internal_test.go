package discovery

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/protocols/snmp"
)

// ipMIBAgent answers IP-MIB address walks with a table that a test changes,
// standing in for an agent whose interface mask is reconfigured at runtime.
type ipMIBAgent struct {
	// answered is the credential every device answered its profile with.
	answered snmp.CredentialRef

	mu     sync.Mutex
	tables map[string][]SNMPIPAddress
	down   map[string]bool
}

func (a *ipMIBAgent) set(ip string, prefix int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.tables[ip] = []SNMPIPAddress{{Address: ip, Prefix: prefix, IfIndex: 1}}
}

func (a *ipMIBAgent) walk(_ context.Context, ip string, ref snmp.CredentialRef) ([]SNMPIPAddress, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if ref != a.answered {
		return nil, errors.New("walked with a credential the device did not answer")
	}
	if a.down[ip] {
		return nil, errors.New("request timeout")
	}
	return a.tables[ip], nil
}

// A mask changed after a device's first profile has to reach the bad-mask
// check, and so does its fix: QueueProfile skips a profiled device, so only the
// per-sweep IP-MIB refresh carries either.
func TestRefreshIPAddressesRaisesAndResolvesAMaskChange(t *testing.T) {
	agent := &ipMIBAgent{
		answered: snmp.CredentialRef{ID: "cred-1", Version: snmp.VersionV2c},
		tables:   map[string][]SNMPIPAddress{}, down: map[string]bool{},
	}
	p := NewDeviceProfiler(DefaultProfilerConfig(), nil)
	p.ipAddresses = agent.walk

	const gateway, host = "10.0.0.1", "10.0.0.20"
	for _, ip := range []string{gateway, host} {
		agent.set(ip, 24)
		p.snmpData[ip] = &SNMPFullData{
			System:      &snmp.SystemInfo{SysName: ip},
			Credential:  agent.answered,
			Interfaces:  []SNMPInterface{{Index: 1, Name: "eth0"}},
			IPAddresses: agent.tables[ip],
		}
	}
	// A device SNMP never answered is not walked.
	p.snmpData["10.0.0.30"] = &SNMPFullData{Errors: []string{"system: request timeout"}}

	p.SetPresent(map[string]bool{gateway: true, host: true})

	d := NewProblemDetector()
	d.SetGatewaySource(func() string { return gateway })
	sweep := func() map[string]bool {
		t.Helper()
		p.RefreshIPAddresses(t.Context())
		var devices []*DiscoveredDevice
		for _, ip := range []string{gateway, host} {
			devices = append(
				devices,
				&DiscoveredDevice{MAC: "02:00:00:00:00:" + ip[len(ip)-2:], IP: ip, SNMPData: p.GetSNMPData(ip)},
			)
		}
		result, err := d.Scan(t.Context(), devices)
		if err != nil {
			t.Fatalf("Scan: %v", err)
		}
		flagged := map[string]bool{}
		for _, problem := range result.Problems {
			if problem.Type == ProblemTypeBadMask && problem.Status != ProblemStatusResolved {
				flagged[problem.IPAddress] = true
			}
		}
		return flagged
	}

	if got := sweep(); len(got) != 0 {
		t.Fatalf("baseline flagged %v, want nothing", got)
	}
	agent.set(host, 16)
	if got := sweep(); !got[host] {
		t.Fatalf("after the mask change flagged %v, want %s", got, host)
	}
	agent.down[host] = true
	if got := sweep(); !got[host] {
		t.Fatalf("a failed walk flagged %v; it must keep the last-known mask and %s", got, host)
	}
	agent.down[host] = false
	agent.set(host, 24)
	if got := sweep(); len(got) != 0 {
		t.Fatalf("after the fix flagged %v, want nothing", got)
	}
}
