package enumerate

import (
	"context"
	"net/netip"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/discovery"
)

// memory keeps the IPv6 addresses of the sweeps, as the database does.
type memory struct {
	sweepRecorder

	addresses []discovery.IPv6Address
}

func (m *memory) PersistSweep(ctx context.Context, sweep discovery.DeviceSweep) error {
	for device, hearing := range sweep.Heard {
		for _, address := range hearing.IPv6 {
			m.addresses = append(m.addresses, discovery.IPv6Address{MAC: device.MAC, Address: address})
		}
	}
	return m.sweepRecorder.PersistSweep(ctx, sweep)
}

func (m *memory) StoredIPv6(context.Context, string) ([]discovery.IPv6Address, error) {
	return m.addresses, nil
}

// A phone that had an IPv4 address uses only IPv6 now and never sends anything to this
// computer, which starts again each night and so knows it from the database only, or not
// even from there.
func TestADeviceThatUsesOnlyIPv6IsHeardForAsLongAsItIsThere(t *testing.T) {
	for name, learned := range map[string]bool{"address learned before": true, "address never learned": false} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) { hearPhoneFor30Days(t, learned) })
		})
	}
}

func hearPhoneFor30Days(t *testing.T, learned bool) {
	stored := &memory{}
	scan := func(there bool) bool {
		l := newLink()
		l.add("fe80::c", otherMAC, neighReachable)
		if there {
			l.macs["fe80::b"] = phoneMAC
			if !learned {
				l.answers = []netip.Addr{netip.MustParseAddr("fe80::b")}
			}
		}
		d := NewDeviceDiscovery("lo")
		d.SetDBWriter(stored)
		d.SetGatewayLookup(func(string) (string, error) { return "192.0.2.1", nil })
		d.arpScanner = sweptSite()
		d.aggregateResults(time.Now(), l.scanner().sweep(t.Context(), "test0", l.remembers(stored.addresses...)))
		sweep := stored.sweeps[len(stored.sweeps)-1]
		require.NotEmpty(t, sweep.Covered)
		require.Empty(t, sweep.NotAsked)
		for device, hearing := range sweep.Heard {
			if device.MAC == phoneMAC && hearing.IPv6Only {
				return true
			}
		}
		return false
	}
	if learned {
		stored.addresses = []discovery.IPv6Address{{MAC: phoneMAC, Address: "fe80::b"}}
	}
	for day := range 30 {
		there := day != 7 // it sleeps through one scan
		require.Equal(t, there, scan(there), "day %d", day)
		time.Sleep(24 * time.Hour)
	}
	require.False(t, scan(false), "it has gone, so its day counts")
}
