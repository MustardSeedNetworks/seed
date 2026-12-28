package api

// server_routes_telemetry.go holds the telemetry route table, registered by
// setupRoutes.

import (
	"net/http"

	"github.com/MustardSeedNetworks/roots/pkg/httpserver/route"

	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
)

// setupTelemetryRoutes registers telemetry routes.
func (s *Server) setupTelemetryRoutes() {
	op := roles.Operator
	get := []string{http.MethodGet}
	post := []string{http.MethodPost}
	getPost := []string{http.MethodGet, http.MethodPost}
	getPut := []string{http.MethodGet, http.MethodPut}
	postDelete := []string{http.MethodPost, http.MethodDelete}
	s.routes.RegisterAll([]route.Route{
		{Path: APIVersionPrefix + "/telemetry/link", Handler: s.handleLink, Methods: get, Auth: true},
		{Path: APIVersionPrefix + "/telemetry/cable", Handler: s.handleCable, Methods: get, Auth: true},
		// The NIC driver's own error counters (#416). Linux only; the handler
		// refuses elsewhere with a 501 that names the reason.
		{
			Path:    APIVersionPrefix + "/telemetry/interface/driver-stats",
			Handler: s.handleDriverStats,
			Methods: get,
			Auth:    true,
		},
		// GET only, the one method handleDNS serves; POST was declared as well and
		// passed auth and CSRF only to be refused with a 405 (#3261).
		{Path: APIVersionPrefix + "/telemetry/dns", Handler: s.handleDNS, Methods: get, Auth: true},
		{Path: APIVersionPrefix + "/telemetry/gateway", Handler: s.handleGateway, Methods: get, Auth: true},
		// Reads the lease this host already holds — no DISCOVER is sent and no
		// target is supplied, so it is a read of local state rather than an
		// active scan. Rate limited all the same: it shells out to a platform
		// command, and there is no reason to allow that in a tight loop.
		{
			Path:    APIVersionPrefix + "/telemetry/dhcp/lease",
			Handler: s.handleDHCPLease,
			Methods: getPost,
			Limiter: limitEndpoint,
			Auth:    true,
			CSRF:    true,
		},
		{
			// Operator+ and rate-limited: this restarts the DHCP client on a
			// live interface, so it is a persistent write in every sense that
			// matters even though nothing is written to disk (#170).
			Path:    APIVersionPrefix + "/telemetry/dhcp/renew",
			Handler: s.requireStepUp(s.handleRenewDHCPLease),
			Methods: post,
			Scope:   op,
			Limiter: limitEndpoint,
			Auth:    true,
			CSRF:    true,
		},
		{
			Path:    APIVersionPrefix + "/telemetry/dhcp/rogue",
			Handler: s.handleRogueDHCP,
			Methods: getPost,
			Scope:   op,
			Auth:    true,
			CSRF:    true,
		},
		{
			// GET only, the one method handleRogueDHCPServers serves; POST was
			// declared as well and reached the handler only to be refused (#3261).
			Path:    APIVersionPrefix + "/telemetry/dhcp/rogue/servers",
			Handler: s.handleRogueDHCPServers,
			Methods: get,
			Auth:    true,
		},
		{
			Path:    APIVersionPrefix + "/telemetry/dhcp/rogue/config",
			Handler: s.handleRogueDHCPConfig,
			Methods: getPut,
			Scope:   op,
			Auth:    true,
			CSRF:    true,
		},
		{Path: APIVersionPrefix + "/telemetry/vlan", Handler: s.handleVLAN, Methods: get, Auth: true},
		{
			// POST and DELETE, the two methods handleVLANInterface serves. This
			// declared GET/POST/PUT, so the method gate refused every DELETE and
			// a sub-interface could be created but never removed (#3261).
			Path:    APIVersionPrefix + "/telemetry/vlan/interface",
			Handler: s.requireStepUp(s.handleVLANInterface),
			Methods: postDelete,
			Scope:   op, // POST/DELETE change live kernel VLAN sub-interfaces (writeGated: operator+)
			Auth:    true,
			CSRF:    true,
		},
		{
			Path:    APIVersionPrefix + "/iperf/info",
			Handler: s.handleIperfInfo,
			Methods: get,
			Auth:    true,
		},
		{
			// POST, not GET: handleIperfServer answers 405 to anything else, and
			// the route declared `get`, so the methodGate and the handler
			// refused opposite halves and NOTHING worked — start and stop were
			// both dead on every role. Operator+, because it binds a listener.
			Path:    APIVersionPrefix + "/iperf/server",
			Handler: s.handleIperfServer,
			Methods: post,
			Scope:   op,
			Auth:    true,
			CSRF:    true,
		},
		{
			Path:    APIVersionPrefix + "/iperf/server/status",
			Handler: s.handleIperfServerStatus,
			Methods: get,
			Auth:    true,
		},
		{
			Path:    APIVersionPrefix + "/iperf/suggestions",
			Handler: s.handleIperfSuggestions,
			Methods: get,
			Auth:    true,
		},
		{
			Path:    APIVersionPrefix + "/telemetry/probes/settings",
			Handler: s.handleHealthChecksSettings,
			Methods: getPut,
			Scope:   op,
			Auth:    true,
			CSRF:    true,
		},
		{
			// GET only, the one method handleHealthChecks serves; POST was
			// declared as well and reached the handler only to be refused (#3261).
			Path:    APIVersionPrefix + "/telemetry/probes/run",
			Handler: s.handleHealthChecks,
			Methods: get,
			Limiter: limitEndpoint,
			Auth:    true,
		},
		// Anomaly detection is Pro (LICENSE_STRATEGY §2). It reads the unified
		// anomaly store's source=probe slice (ADR-0021/0025); the legacy
		// results/history/scores/sla/alerts read-path over health_check_results
		// was deleted as dead code (ADR-0026).
		{
			Path:    APIVersionPrefix + "/telemetry/probes/anomalies",
			Handler: s.handleHealthCheckAnomalies,
			Methods: get,
			Feature: "anomaly_detection",
			Auth:    true,
		},
		// SNMP-sourced anomalies on polled devices, gated like the probe
		// anomalies above.
		{
			Path:    APIVersionPrefix + "/telemetry/snmp/anomalies",
			Handler: s.handleSNMPAnomalies,
			Methods: get,
			Feature: "anomaly_detection",
			Auth:    true,
		},
		// Duplicate IP and rogue DHCP anomalies, gated the same way.
		{
			Path:    APIVersionPrefix + "/telemetry/wired/anomalies",
			Handler: s.handleWiredAnomalies,
			Methods: get,
			Feature: "anomaly_detection",
			Auth:    true,
		},
		// #175's bounded history read surface. Reads only, so no role gate;
		// the window each licence tier can answer is resolved per request
		// from the retention horizons rather than gated as a feature, so a
		// Free deployment gets its 7 days rather than a 422.
		{
			Path:    APIVersionPrefix + "/history/probes/{probeId}",
			Handler: s.handleProbeHistory,
			Methods: get,
			Auth:    true,
		},
		{
			Path:    APIVersionPrefix + "/history/anomalies",
			Handler: s.handleAnomalyHistory,
			Methods: get,
			Auth:    true,
		},
		{
			Path:    APIVersionPrefix + "/history/telemetry",
			Handler: s.handleTelemetryHistory,
			Methods: get,
			Auth:    true,
		},
		{
			Path:    APIVersionPrefix + "/telemetry/snmp/settings",
			Handler: s.handleSNMPSettings,
			Methods: getPut,
			Scope:   op,
			Auth:    true,
			CSRF:    true,
		},
		{
			Path:    APIVersionPrefix + "/telemetry/system/health",
			Handler: s.handleSystemHealth,
			Methods: get,
			Auth:    true,
		},
		{Path: APIVersionPrefix + "/telemetry/ipconfig", Handler: s.handleIPConfig, Methods: get, Auth: true},
		{
			Path:    APIVersionPrefix + "/telemetry/ipconfig/settings",
			Handler: s.requireStepUp(s.handleIPSettings),
			Methods: getPut,
			Scope:   op,
			Auth:    true,
			CSRF:    true,
		},
		{
			Path:    APIVersionPrefix + "/telemetry/ipconfig/settings/keep",
			Handler: s.requireStepUp(s.handleIPSettingsKeep),
			Methods: post,
			Scope:   op,
			Auth:    true,
			CSRF:    true,
		},
		{
			Path:    APIVersionPrefix + "/telemetry/ipconfig/settings/end-trial",
			Handler: s.requireStepUp(s.handleIPSettingsEndTrial),
			Methods: post,
			Scope:   op,
			Auth:    true,
			CSRF:    true,
		},
		{
			Path:    APIVersionPrefix + "/telemetry/ipconfig/settings/reset",
			Handler: s.requireStepUp(s.handleIPSettingsReset),
			Methods: post,
			Scope:   op,
			Auth:    true,
			CSRF:    true,
		},
		{
			// GET reads the cached answer, POST forces a refresh; PUT was declared
			// as well and reached the handler only to be refused (#3261).
			Path:    APIVersionPrefix + "/telemetry/publicip",
			Handler: s.handlePublicIP,
			Methods: getPost,
			Auth:    true,
			CSRF:    true,
		},
	})
}
