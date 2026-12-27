package discovery_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/discovery"
)

func TestDeviceNetworkMatch(t *testing.T) {
	const here, there, shared = "02:00:00:00:00:A1", "02:00:00:00:00:B1", "00:00:5E:00:01:01"
	const none, unknown = discovery.NoGateway, ""
	for name, tc := range map[string]struct {
		before, now string
		want        discovery.NetworkMatch
	}{
		"the same gateway":             {here, here, discovery.SameNetwork},
		"another gateway":              {here, there, discovery.AnotherNetwork},
		"the gateway is silent":        {here, unknown, discovery.UnsureNetwork},
		"it was not known":             {unknown, here, discovery.UnsureNetwork},
		"neither is known":             {unknown, unknown, discovery.UnsureNetwork},
		"no gateway on either":         {none, none, discovery.SameNetwork},
		"no gateway any more":          {here, none, discovery.UnsureNetwork},
		"a gateway since":              {none, here, discovery.UnsureNetwork},
		"the same shared address":      {shared, shared, discovery.SameNetwork},
		"a shared address and another": {here, shared, discovery.UnsureNetwork},
	} {
		t.Run(name, func(t *testing.T) {
			at := func(prefix, mac string) discovery.DeviceNetwork {
				return discovery.DeviceNetwork{Prefix: prefix, GatewayMAC: mac}
			}
			before := at("192.0.2.0/24", tc.before)
			require.Equal(t, tc.want, before.Match(at("192.0.2.0/24", tc.now)))
			require.Equal(t, discovery.AnotherNetwork, before.Match(at("192.0.2.0/25", tc.now)), "another range")
			require.Equal(t, discovery.UnsureNetwork, before.Match(at("", tc.now)), "no range")
		})
	}
}
