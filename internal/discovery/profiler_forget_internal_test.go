package discovery

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/protocols/snmp"
)

func TestForgetDropsWhatIsKnownByAddress(t *testing.T) {
	const ip, other = "192.0.2.5", "192.0.2.6"
	for name, forget := range map[string]func(*DeviceProfiler){
		"all":         (*DeviceProfiler).Forget,
		"one address": func(p *DeviceProfiler) { p.ForgetAddress(ip) },
	} {
		t.Run(name, func(t *testing.T) {
			p := NewDeviceProfiler(DefaultProfilerConfig(), noSNMPCredentials{})
			p.profiles = map[string]*DeviceProfile{ip: {}, other: {}}
			p.snmpData[ip] = &SNMPFullData{}
			p.resolvedNames[ip] = &ResolvedNames{MDNSName: "printer.local"}
			p.mdnsResolver.SetName(ip, "printer.local")
			run := &profilingRun{}
			p.profiling[ip] = run

			forget(p)
			require.False(t, p.IsProfiled(ip))
			require.Equal(t, name == "one address", p.IsProfiled(other))
			require.Nil(t, p.GetSNMPData(ip))
			require.Nil(t, p.GetResolvedNames(ip))
			_, cached := p.mdnsResolver.GetCached(ip)
			require.False(t, cached)

			// A device that was being profiled meanwhile is the one before.
			p.storeProfileAndLog(t.Context(), run, ip, &DeviceProfile{})
			require.False(t, p.IsProfiled(ip))
		})
	}
}

func TestARefreshOfTheDeviceBeforeIsDropped(t *testing.T) {
	const ip = "192.0.2.5"
	p := NewDeviceProfiler(DefaultProfilerConfig(), noSNMPCredentials{})
	p.snmpData[ip] = &SNMPFullData{System: &snmp.SystemInfo{}}
	p.ipAddresses = func(context.Context, string, snmp.CredentialRef) ([]SNMPIPAddress, error) {
		p.ForgetAddress(ip)
		p.snmpData[ip] = &SNMPFullData{} // the device at the address now
		return []SNMPIPAddress{{}}, nil
	}
	p.RefreshIPAddresses(t.Context())
	require.Empty(t, p.GetSNMPData(ip).IPAddresses)
}

// A device that is gone cannot answer.
func TestARefreshAsksOnlyDevicesThatAreThere(t *testing.T) {
	const ip, gone = "192.0.2.5", "192.0.2.6"
	p := NewDeviceProfiler(DefaultProfilerConfig(), noSNMPCredentials{})
	for _, address := range []string{ip, gone} {
		p.snmpData[address] = &SNMPFullData{System: &snmp.SystemInfo{}}
	}
	asked := make(chan string, 9)
	p.ipAddresses = func(ctx context.Context, ip string, _ snmp.CredentialRef) ([]SNMPIPAddress, error) {
		asked <- ip
		p.Pause() // the link came up meanwhile
		return nil, ctx.Err()
	}
	p.SetPresent(map[string]bool{ip: true})
	p.RefreshIPAddresses(t.Context())
	require.Equal(t, ip, <-asked)
	p.RefreshIPAddresses(t.Context())
	p.SetPresent(map[string]bool{})
	p.RefreshIPAddresses(t.Context())
	require.Empty(t, asked)
}

func TestWhatWaitsIsNotAskedAfterAPause(t *testing.T) {
	const ip = "192.0.2.5"
	p := NewDeviceProfiler(DefaultProfilerConfig(), noSNMPCredentials{})
	p.stopCh = make(chan struct{}) // takes requests, but nobody works on them
	require.Error(t, p.QueueProfile(ip), "nobody has been heard yet")
	p.SetPresent(map[string]bool{ip: true})
	require.NoError(t, p.QueueProfile(ip))
	p.Pause()
	p.profileDevice(<-p.queue)
	require.False(t, p.IsProfiled(ip))

	p.SetPresent(map[string]bool{ip: true})
	require.NoError(t, p.QueueProfile(ip))
	p.SetPresent(map[string]bool{}) // it has gone while it waited
	p.profileDevice(<-p.queue)
	require.False(t, p.IsProfiled(ip))
	require.False(t, p.IsProfiling(ip))
}
