package api

import (
	"context"

	"github.com/MustardSeedNetworks/seed/internal/discovery"
	"github.com/MustardSeedNetworks/seed/internal/polling"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp"
)

// whereabouts tells which network this computer is on.
type whereabouts interface {
	// Here is the network now, as far as it is known.
	Here() discovery.DeviceNetwork
	// SweptHere is Here if it is known and the last sweep ended on it, else the zero value.
	SweptHere() discovery.DeviceNetwork
	// HasAddress reports whether device was heard at its address on this network.
	HasAddress(device *discovery.DiscoveredDevice) bool
}

// targetRest is why target is not polled now. The device at its address on another network
// is another one, which must neither be asked nor be taken for the target's.
func (s *Server) targetRest(target *polling.Target) polling.Rest {
	var here discovery.DeviceNetwork
	if s.where != nil {
		here = s.where.Here()
	}
	switch {
	case !target.Found:
		return polling.RestNone
	case target.Superseded:
		return polling.RestSuperseded
	case target.Unmatchable:
		return polling.RestUnmatched
	case target.Network.Prefix == "":
		return polling.RestUnheard
	case here.Prefix == "":
		return polling.RestUndecided
	}
	match := discovery.DeviceNetwork(target.Network).Match(here)
	switch {
	case match == discovery.SameNetwork:
		return polling.RestNone
	case match == discovery.UnsureNetwork && here.GatewayMAC == "":
		return polling.RestRouter
	default:
		return polling.RestElsewhere
	}
}

// pollerTargets is store as the poller reads it: what the licence covers and does not rest.
func (s *Server) pollerTargets(store snmp.PollerStorage) snmp.PollerStorage {
	return targetsHere{
		PollerStorage: licensedPollerTargets{PollerStorage: store, limit: s.pollingTargetLimit},
		rest:          s.targetRest,
	}
}

// followNetwork polls the targets of the network that the computer is on, whenever it changes.
func (s *Server) followNetwork() {
	s.deviceDiscovery().FollowNetwork(func() { s.reloadSNMPPoller(context.Background()) })
}

// targetsHere leaves out the targets that rest.
type targetsHere struct {
	snmp.PollerStorage

	rest func(*polling.Target) polling.Rest
}

func (h targetsHere) ListEnabled(ctx context.Context) ([]*polling.Target, error) {
	enabled, err := h.PollerStorage.ListEnabled(ctx)
	return awake(enabled, h.rest), err
}

func awake(targets []*polling.Target, rest func(*polling.Target) polling.Rest) []*polling.Target {
	out := make([]*polling.Target, 0, len(targets))
	for _, target := range targets {
		if rest(target) == polling.RestNone {
			out = append(out, target)
		}
	}
	return out
}
