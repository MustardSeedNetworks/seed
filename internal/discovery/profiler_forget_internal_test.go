package discovery

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/protocols/snmp"
)

func TestForgetDropsWhatIsKnownByAddress(t *testing.T) {
	const ip = "192.0.2.5"
	p := NewDeviceProfiler(DefaultProfilerConfig(), noSNMPCredentials{})
	before := p.network
	p.keep(before, func() {
		p.profiles[ip] = &DeviceProfile{}
		p.snmpData[ip] = &SNMPFullData{}
		p.resolvedNames[ip] = &ResolvedNames{MDNSName: "printer.local"}
	})
	p.mdnsResolver.SetName(ip, "printer.local")
	require.True(t, p.IsProfiled(ip))

	p.Forget()
	require.False(t, p.IsProfiled(ip))
	require.Nil(t, p.GetSNMPData(ip))
	require.Nil(t, p.GetResolvedNames(ip))
	_, cached := p.mdnsResolver.GetCached(ip)
	require.False(t, cached)

	// A device that was being profiled meanwhile is one of the network before.
	p.storeProfileAndLog(t.Context(), before, ip, &DeviceProfile{})
	require.False(t, p.IsProfiled(ip))
}

func TestARefreshFromTheNetworkBeforeIsDropped(t *testing.T) {
	const ip = "192.0.2.5"
	p := NewDeviceProfiler(DefaultProfilerConfig(), noSNMPCredentials{})
	p.snmpData[ip] = &SNMPFullData{System: &snmp.SystemInfo{}}
	p.ipAddresses = func(context.Context, string, snmp.CredentialRef) ([]SNMPIPAddress, error) {
		p.Forget()
		p.snmpData[ip] = &SNMPFullData{} // the device at the address on the new network
		return []SNMPIPAddress{{}}, nil
	}
	p.RefreshIPAddresses(t.Context())
	require.Empty(t, p.GetSNMPData(ip).IPAddresses)
}
