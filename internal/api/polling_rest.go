package api

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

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

// restReason tells a person why a target is not asked.
func restReason(rest polling.Rest) string {
	switch rest {
	case polling.RestSuperseded:
		return "You added a target for this address yourself, which is polled instead."
	case polling.RestUnheard:
		return "Seed has not heard this device on this network yet."
	case polling.RestUnmatched:
		return "It was added before targets had a network, and Seed can't tell if this is the same device."
	case polling.RestUndecided:
		return "Seed doesn't know yet which network this is."
	case polling.RestRouter:
		return "Seed is waiting for the router's address, which tells this network from others."
	case polling.RestElsewhere:
		return "It was found on another network."
	case polling.RestNone:
	}
	return ""
}

// refuseResting answers a request to ask target now if it rests, and reports whether it did.
func (s *Server) refuseResting(w http.ResponseWriter, r *http.Request, target *polling.Target) bool {
	rest := s.targetRest(target)
	if rest == polling.RestNone {
		return false
	}
	writeErr(w, r, apierr.New(apierr.Conflict, "This target rests. "+restReason(rest),
		"To poll whichever device has this address on every network, choose that in the target list."))
	return true
}

// logWaiting tells after an update that the targets added before targets had a network are
// not polled yet.
func logWaiting(ctx context.Context, logger *slog.Logger, store snmp.PollerStorage) {
	enabled, err := store.ListEnabled(ctx)
	if err != nil {
		return // the poller reports it when it starts
	}
	waiting, unmatched := 0, 0
	for _, target := range enabled {
		if !target.Found || target.Superseded || target.Network != (polling.Network{}) {
			continue
		}
		waiting++
		if target.Unmatchable {
			unmatched++
		}
	}
	if waiting > 0 {
		logger.InfoContext(ctx, "Polling targets rest until a scan hears their device, which "+
			"cannot tell one without a known MAC address; the target list names the reason",
			"targets", waiting, "without_mac", unmatched)
	}
}

// followNetwork ends the polls of the targets that rest whenever the network changes. The
// poller asks for the others by itself.
func (s *Server) followNetwork() {
	s.deviceDiscovery().FollowNetwork(func() {
		if s.snmpAsker != nil {
			s.snmpAsker.EndResting()
		}
	})
}

func (s *Server) targetRests(target *polling.Target) bool {
	return s.targetRest(target) != polling.RestNone
}

// awake leaves out the targets that rest.
func awake(targets []*polling.Target, rest func(*polling.Target) polling.Rest) []*polling.Target {
	out := make([]*polling.Target, 0, len(targets))
	for _, target := range targets {
		if rest(target) == polling.RestNone {
			out = append(out, target)
		}
	}
	return out
}
