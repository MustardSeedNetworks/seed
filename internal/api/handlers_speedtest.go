package api

// handlers_speedtest.go holds the speed test's wire shape and the keeper the
// speedtest job kind hands a finished result to (ADR-0005). Runs go through
// POST /jobs; there is no speed test route of its own.

import (
	"context"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/app"
	"github.com/MustardSeedNetworks/seed/internal/diagnostics/speedtest"
	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// ============================================================================
// Speedtest Types
// ============================================================================

// SpeedtestResponse represents the speedtest results for the API.
type SpeedtestResponse struct {
	Download     float64 `json:"download"` // Mbps
	Upload       float64 `json:"upload"`   // Mbps
	Latency      float64 `json:"latency"`  // ms
	Server       string  `json:"server"`   // Server name
	Location     string  `json:"location"` // Server location
	Host         string  `json:"host"`     // Server host
	Distance     float64 `json:"distance"` // km
	Timestamp    string  `json:"timestamp"`
	TestDuration float64 `json:"testDuration"` // seconds
}

// recordSpeedtest keeps a finished test for the reports' bandwidth figures.
// Failing to store it costs the report a point, not the operator the result.
func (s *Server) recordSpeedtest(ctx context.Context, res *speedtest.Result) {
	var iface string
	if s.netManager() != nil {
		iface = s.netManager().GetCurrentInterface()
	}
	if err := app.RecordSpeedtest(ctx, s.persistence(), iface, res); err != nil {
		logging.FromContext(ctx).WarnContext(ctx, "storing speed test result failed", "error", err)
	}
}

// toSpeedtestResponse maps a speedtest.Result to the job's result shape.
func toSpeedtestResponse(r *speedtest.Result) SpeedtestResponse {
	return SpeedtestResponse{
		Download:     r.Download,
		Upload:       r.Upload,
		Latency:      r.Latency,
		Server:       r.Server,
		Location:     r.Location,
		Host:         r.Host,
		Distance:     r.Distance,
		Timestamp:    r.Timestamp.Format(time.RFC3339),
		TestDuration: r.TestDuration,
	}
}
