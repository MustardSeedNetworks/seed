package api

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/roots/pkg/apierr/classify"
	"github.com/MustardSeedNetworks/roots/pkg/logsafe"

	"github.com/MustardSeedNetworks/seed/internal/capabilities"
	"github.com/MustardSeedNetworks/seed/internal/discovery"
	"github.com/MustardSeedNetworks/seed/internal/i18n"
	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// ============================================================================
// Path Discovery Handlers (Sprint 3 - L2/L3 path tracing)
// ============================================================================

// Path discovery method constants.
const (
	PathMethodL2   = "l2"
	PathMethodL3   = "l3"
	PathMethodBoth = "both"
)

// Path discovery timing constants.
const (
	// pathDiscoveryTimeoutMin is the timeout in minutes for path discovery operations.
	pathDiscoveryTimeoutMin = 2

	// tracerouteMaxHops is the maximum number of hops for traceroute operations.
	tracerouteMaxHops = 30
)

// PathRequest represents a path discovery request.
type PathRequest struct {
	Source      string `json:"source"      validate:"required"`                     // IP address or "self" for local machine
	Destination string `json:"destination" validate:"required"`                     // IP address or hostname
	Method      string `json:"method"      validate:"required,oneof=l3 l2 both"`    // route resolution method
	Protocol    string `json:"protocol"    validate:"omitempty,oneof=icmp udp tcp"` // L3 traceroute protocol
	Port        int    `json:"port"        validate:"omitempty,gte=1,lte=65535"`    // TCP/UDP traceroute port
}

// PathResponse contains both L2 and L3 path information.
type PathResponse struct {
	L3Path *TracerouteResult `json:"l3Path,omitempty"`
	L2Path *L2PathResult     `json:"l2Path,omitempty"`
}

// TracerouteResult is the flat transport view of discovery.TracerouteResult
// (an L3 path), mirroring its wire shape so the published schema does not
// depend on the discovery domain package.
type TracerouteResult struct {
	Target    string          `json:"target"`
	TargetIP  string          `json:"targetIp"`
	Protocol  string          `json:"protocol"`
	Port      int             `json:"port,omitempty"`
	Hops      []TracerouteHop `json:"hops"`
	Completed bool            `json:"completed"`
	Error     string          `json:"error,omitempty"`
}

// TracerouteHop is the flat transport view of a single L3 traceroute hop.
type TracerouteHop struct {
	TTL      int           `json:"ttl"`
	IP       string        `json:"ip,omitempty"`
	Hostname string        `json:"hostname,omitempty"`
	RTT      time.Duration `json:"rtt"`
	State    string        `json:"state"`
	Route    *HopRoute     `json:"route,omitempty"`
}

// HopRoute is the flat transport view of discovery.HopRoute: the route the
// hop's own SNMP forwarding table holds toward the trace target. Absent when
// no discovered device answers on the hop's address with a read table.
type HopRoute struct {
	Device         string `json:"device"`
	Destination    string `json:"destination"`
	Prefix         int    `json:"prefix"`
	NextHop        string `json:"nextHop,omitempty"`
	IfIndex        int    `json:"ifIndex,omitempty"`
	Interface      string `json:"interface,omitempty"`
	Type           string `json:"type,omitempty"`
	Protocol       string `json:"protocol,omitempty"`
	TableTruncated bool   `json:"tableTruncated,omitempty"`
}

// L2PathResult is the flat transport view of discovery.L2PathResult (an L2
// switch path).
type L2PathResult struct {
	Hops []L2Hop `json:"hops"`
}

// L2Hop is the flat transport view of a single L2 hop. IngressPort/EgressPort
// keep pointer semantics (no omitempty) so an unknown port stays null on the
// wire, matching the domain shape.
type L2Hop struct {
	Device      string    `json:"device"`
	DeviceIP    string    `json:"deviceIp"`
	IngressPort *PortInfo `json:"ingressPort"`
	EgressPort  *PortInfo `json:"egressPort"`
	Source      string    `json:"source"`
}

// PortInfo is the flat transport view of a switch port on an L2 hop.
type PortInfo struct {
	Name        string `json:"name"`
	Index       int    `json:"index"`
	Speed       string `json:"speed"`
	Duplex      string `json:"duplex"`
	VLANs       []int  `json:"vlans"`
	IsTrunk     bool   `json:"isTrunk"`
	ConnectedTo string `json:"connectedTo"`
}

// toTracerouteResult maps an L3 traceroute result onto its flat transport view,
// preserving nil so an absent L3 path stays omitted. Each hop carries the route
// its own table holds toward the target when one of devices answers on it.
func toTracerouteResult(
	result *discovery.TracerouteResult,
	devices []*discovery.DiscoveredDevice,
) *TracerouteResult {
	if result == nil {
		return nil
	}
	hops := make([]TracerouteHop, 0, len(result.Hops))
	for _, h := range result.Hops {
		hops = append(hops, TracerouteHop{
			TTL:      h.TTL,
			IP:       h.IP,
			Hostname: h.Hostname,
			RTT:      h.RTT,
			State:    h.State,
			Route:    toHopRoute(discovery.RouteForHop(devices, h.IP, result.TargetIP)),
		})
	}
	return &TracerouteResult{
		Target:    result.Target,
		TargetIP:  result.TargetIP,
		Protocol:  result.Protocol,
		Port:      result.Port,
		Hops:      hops,
		Completed: result.Completed,
		Error:     result.Error,
	}
}

func toHopRoute(route *discovery.HopRoute) *HopRoute {
	if route == nil {
		return nil
	}
	return &HopRoute{
		Device:         route.Device,
		Destination:    route.Destination,
		Prefix:         route.Prefix,
		NextHop:        route.NextHop,
		IfIndex:        route.IfIndex,
		Interface:      route.Interface,
		Type:           route.Type,
		Protocol:       route.Protocol,
		TableTruncated: route.TableTruncated,
	}
}

// toL2PathResult maps an L2 switch path onto its flat transport view,
// preserving nil so an absent L2 path stays omitted.
func toL2PathResult(result *discovery.L2PathResult) *L2PathResult {
	if result == nil {
		return nil
	}
	hops := make([]L2Hop, 0, len(result.Hops))
	for _, h := range result.Hops {
		hops = append(hops, L2Hop{
			Device:      h.Device,
			DeviceIP:    h.DeviceIP,
			IngressPort: toPortInfo(h.IngressPort),
			EgressPort:  toPortInfo(h.EgressPort),
			Source:      h.Source,
		})
	}
	return &L2PathResult{Hops: hops}
}

// toPortInfo maps a switch port onto its flat transport view, preserving nil.
func toPortInfo(port *discovery.PortInfo) *PortInfo {
	if port == nil {
		return nil
	}
	return &PortInfo{
		Name:        port.Name,
		Index:       port.Index,
		Speed:       port.Speed,
		Duplex:      port.Duplex,
		VLANs:       port.VLANs,
		IsTrunk:     port.IsTrunk,
		ConnectedTo: port.ConnectedTo,
	}
}

// handlePath performs L2 and/or L3 path discovery between two endpoints.
//
// POST /api/discovery/path
//
// This endpoint traces the network path between a source and destination:
//   - L3 path: Uses traceroute (ICMP/UDP/TCP) to find Layer 3 (IP) hops
//   - L2 path: Uses LLDP/CDP neighbor data to find Layer 2 (switch) hops
//   - Both: Provides complete network path visibility
//
// Request body:
//
//	{
//	  "source": "192.168.1.100",      // Source IP or "self"
//	  "destination": "192.168.1.200", // Destination IP or hostname
//	  "method": "both",               // "l3", "l2", or "both"
//	  "protocol": "icmp",             // "icmp", "udp", "tcp" (for L3)
//	  "port": 80                      // Port for tcp/udp (optional)
//	}
//
// Response contains L3Path and/or L2Path based on the requested method.
//
// L3 Path (traceroute):
//   - Shows IP-level hops (routers, gateways)
//   - Includes RTT measurements and hop addresses
//   - Useful for Internet routing and WAN connectivity
//
// L2 Path (switch path):
//   - Shows switch-level hops using LLDP/CDP data
//   - Includes ingress/egress port information
//   - Enriched with SNMP data when available
//   - Useful for LAN troubleshooting and VLAN tracing
//
// Authentication: Required
// Rate limiting: Recommended (can be resource-intensive)
//
// Error responses:
//   - 400: invalid input, including a destination name that does not resolve
//   - 403: no raw-socket privilege for the traceroute (with the platform's fix)
//   - 404: a device not discovered, or no LLDP/CDP neighbours for a switch path
//   - 422: no local address to start a path from "self", or a protocol this
//     system cannot trace with
//   - 502: no route to the destination, or it did not answer
//   - 503: device discovery not running
func (s *Server) handlePath(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	localizer := i18n.FromRequest(r)

	var req PathRequest
	if !decodeJSONStrictLocalized(w, r, &req, MaxBodySizeJSON, logger, localizer) {
		return
	}

	if req.Source == "" {
		writeErr(w, r, apierr.Invalid("source", "Choose where the path starts.",
			"Pick a source device, or `self` for this host."))
		return
	}
	if req.Destination == "" {
		writeErr(w, r, apierr.Invalid("destination", "Choose where the path ends.",
			"Enter the destination's IP address or host name."))
		return
	}
	if req.Method == "" {
		req.Method = PathMethodBoth // Default to both L2 and L3
	}
	if req.Protocol == "" {
		req.Protocol = "icmp" // Default to ICMP traceroute
	}

	if req.Method != PathMethodL2 && req.Method != PathMethodL3 && req.Method != PathMethodBoth {
		writeErr(w, r, apierr.Invalid("method", "The path method must be l2, l3 or both.",
			"Send `l2` for the switch path, `l3` for the routed path, or `both`."))
		return
	}

	if req.Method != PathMethodL2 && req.Protocol != protoICMP &&
		!s.requirePlatform(w, r, capabilities.TracerouteTCPUDP) {
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), pathDiscoveryTimeoutMin*time.Minute)
	defer cancel()

	if err := resolvePathDestination(ctx, req.Destination); err != nil {
		writeErr(w, r, err)
		return
	}

	response, err := s.performPathDiscovery(ctx, req, logger)
	if err != nil {
		writeErr(w, r, err)
		return
	}

	apierr.WriteJSON(w, r, logger, http.StatusOK, response)
}

// resolvePathDestination fails fast, as the operator's mistake it usually is,
// when the destination is a name that does not resolve: otherwise the trace
// runs to its timeout and reports a generic failure.
func resolvePathDestination(ctx context.Context, destination string) error {
	if net.ParseIP(destination) != nil {
		return nil
	}
	if _, err := net.DefaultResolver.LookupHost(ctx, destination); err != nil {
		return apierr.Invalid(
			"destination",
			fmt.Sprintf("%s does not resolve to an address.", destination),
			"Check the spelling, or enter the destination's IP address. The DNS tool on the Tools page shows what the name resolves to.",
		).
			WithCause(err)
	}
	return nil
}

// performPathDiscovery runs the requested traces. With method both, one
// trace failing is not a failure: the other's result is returned and the
// failed one is logged. The returned error is already actionable.
func (s *Server) performPathDiscovery(
	ctx context.Context,
	req PathRequest,
	logger *slog.Logger,
) (*PathResponse, error) {
	response := &PathResponse{}
	var l3Err, l2Err error

	if req.Method == PathMethodL3 || req.Method == PathMethodBoth {
		l3Path := s.performL3Trace(ctx, req)
		if l3Path.Error != "" {
			l3Err = l3TraceFailure(req.Destination, l3Path.Error)
			if req.Method == PathMethodL3 {
				return nil, l3Err
			}
			logger.WarnContext(ctx, "L3 traceroute failed; returning the L2 path only", "error", l3Path.Error)
		}
		// The registry alone carries no SNMP data; the service attaches it.
		var devices []*discovery.DiscoveredDevice
		if s.discoveryService() != nil {
			devices = s.discoveryService().GetDevices()
		}
		response.L3Path = toTracerouteResult(l3Path, devices)
	}

	if req.Method == PathMethodL2 || req.Method == PathMethodBoth {
		l2Path, err := s.performL2Trace(ctx, req)
		if err != nil {
			l2Err = l2TraceFailure(req, err)
			if req.Method == PathMethodL2 {
				return nil, l2Err
			}
			logger.WarnContext(ctx, "L2 path discovery failed; returning the L3 path only",
				"error", logsafe.Err(err))
		} else {
			response.L2Path = toL2PathResult(l2Path)
		}
	}

	if response.L3Path == nil && response.L2Path == nil {
		return nil, cmp.Or(l3Err, l2Err)
	}
	return response, nil
}

// l3TraceFailure turns a traceroute's error text into what the operator can
// act on: no raw-socket privilege, no route, a timeout, each with this
// platform's next step.
func l3TraceFailure(destination, text string) *apierr.Error {
	cause := errors.New(text)
	if e := classify.Cause(cause); e != nil {
		return e
	}
	return apierr.Wrap(cause, apierr.Internal,
		fmt.Sprintf("The traceroute to %s stopped on an error inside Seed.", destination),
		"Retry once. If it fails again, report it with the request ID shown here; the service log has the cause.")
}

// l2TraceFailure says why no switch path could be built. The usual reason is
// missing LLDP/CDP data, which a discovery scan with SNMP fills in.
func l2TraceFailure(req PathRequest, err error) *apierr.Error {
	const scanHint = "Run a discovery scan with SNMP enabled so Seed learns the switches and their " +
		"LLDP/CDP neighbours, then trace again. Switches without LLDP or CDP cannot appear in an L2 path."
	switch {
	case errors.Is(err, errDeviceDiscoveryUnavailable):
		return apierr.Wrap(err, apierr.Unavailable,
			"Switch-path tracing is not running: device discovery did not start with the service.",
			"The service log from startup names the reason; fix it, then restart the service.")
	case errors.Is(err, errNoLocalAddress):
		return apierr.Wrap(err, apierr.Precondition,
			"Seed has no IPv4 address on its monitored interface, so it cannot start a path from itself.",
			"Connect the monitored interface or pick another source device.").WithField("source")
	case errors.Is(err, discovery.ErrL2DeviceUnknown):
		return apierr.Wrap(err, apierr.NotFound,
			fmt.Sprintf("Seed has not discovered %s or %s on this network.", req.Source, req.Destination),
			scanHint)
	case errors.Is(err, discovery.ErrL2NoNeighbours):
		return apierr.Wrap(err, apierr.NotFound,
			"No LLDP or CDP neighbour links the source to a switch, so there is no switch path to show.",
			scanHint)
	}
	// An SNMP walk to a switch that timed out or had no route.
	if e := classify.Cause(err); e != nil {
		return e
	}
	return apierr.Wrap(err, apierr.Internal,
		"The switch-path trace stopped on an error inside Seed.",
		"Retry once. If it fails again, report it with the request ID shown here; the service log has the cause.")
}

// TraceHopMessage is the WebSocket message for streaming traceroute hops.
type TraceHopMessage struct {
	Target    string                  `json:"target"`
	TargetIP  string                  `json:"targetIp"`
	Protocol  string                  `json:"protocol"`
	Hop       discovery.TracerouteHop `json:"hop"`
	Completed bool                    `json:"completed"`
}

// performL3Trace performs Layer 3 traceroute with streaming WebSocket updates.
func (s *Server) performL3Trace(ctx context.Context, req PathRequest) *discovery.TracerouteResult {
	// Create tracer with faster settings for responsive UI
	// 1s per-hop timeout (was 3s), max hops - most traces complete in 10-15 hops
	tracer := discovery.NewTracer(1*time.Second, tracerouteMaxHops)

	// Callback to broadcast each hop via SSE
	onHop := func(hop discovery.TracerouteHop, result *discovery.TracerouteResult) bool {
		if s.sseHub() != nil {
			s.sseHub().Broadcast(Message{
				Type: "traceHop",
				Payload: TraceHopMessage{
					Target:    result.Target,
					TargetIP:  result.TargetIP,
					Protocol:  result.Protocol,
					Hop:       hop,
					Completed: result.Completed,
				},
			})
		}
		return true // Continue tracing
	}

	switch req.Protocol {
	case "icmp":
		return tracer.TraceICMPStreaming(ctx, req.Destination, onHop)
	case "udp":
		port := req.Port
		if port == 0 {
			port = 33434 // Traditional traceroute port
		}
		// UDP and TCP still use non-streaming for now
		return tracer.TraceUDP(ctx, req.Destination, port)
	case "tcp":
		port := req.Port
		if port == 0 {
			port = 80 // Default to HTTP
		}
		return tracer.TraceTCP(ctx, req.Destination, port)
	default:
		return tracer.TraceICMPStreaming(ctx, req.Destination, onHop)
	}
}

// The reasons performL2Trace fails before it reaches the path builder.
var (
	errDeviceDiscoveryUnavailable = errors.New("device discovery not available")
	errNoLocalAddress             = errors.New("cannot determine local IP address")
)

// performL2Trace performs Layer 2 path discovery using LLDP/CDP.
func (s *Server) performL2Trace(
	ctx context.Context,
	req PathRequest,
) (*discovery.L2PathResult, error) {
	if s.deviceDiscovery() == nil {
		return nil, errDeviceDiscoveryUnavailable
	}

	// Resolve "self" to local IP if specified
	sourceIP := req.Source
	if sourceIP == "self" {
		_, localIP := s.deviceDiscovery().GetSubnetInfo()
		if localIP == "" {
			return nil, errNoLocalAddress
		}
		sourceIP = localIP
	}

	// Build L2 path
	builder := discovery.NewL2PathBuilder(s.deviceDiscovery(), s.snmpCreds)
	result, err := builder.BuildPath(ctx, sourceIP, req.Destination)
	if err != nil {
		return nil, err
	}

	return result, nil
}
