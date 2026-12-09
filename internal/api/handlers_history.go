package api

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/MustardSeedNetworks/foundation/pkg/apierr"

	"github.com/MustardSeedNetworks/seed/internal/logging"
	"github.com/MustardSeedNetworks/seed/internal/timeseries/history"
	"github.com/MustardSeedNetworks/seed/internal/timeseries/retention"
)

// handlers_history.go is #175's read surface over the tiered time-series store
// seed already keeps. Two series, each over a fixed window: a probe's trend
// and the per-day anomaly count.
//
// Deliberately not a query surface. There is no metric selector, no filter
// expression and no grouping parameter: seed stays handheld-class, competing
// with AirCheck/EtherScope rather than with Zabbix, and it exposes a fixed
// window over what it recorded (#175, "Why the line is here").
//
// The window a tier can answer is resolved once, in resolveHistoryWindow, and
// reported back on every response: a request past the tier's horizon is served
// short and says so rather than erroring.

// errInvalidHistoryRange is returned for a range that is not a positive
// duration.
var errInvalidHistoryRange = errors.New("range must be a positive duration")

// defaultHistoryRange is the window served when the request names none.
const defaultHistoryRange = 24 * time.Hour

// HistoryWindowResponse describes the window a history series was served over.
// It is what lets a client draw an honest chart: Clamped says the tier's
// horizon is shorter than the request, and Source says whether the last bucket
// is still filling.
type HistoryWindowResponse struct {
	From time.Time `json:"from"`
	To   time.Time `json:"to"`
	// Days is the served window in whole days.
	Days int `json:"days"`
	// Resolution is the bucket width: "hourly" or "daily".
	Resolution string `json:"resolution"`
	// Source is "raw" when the series was aggregated from raw rows on read, in
	// which case the final bucket is still filling, or "rollup" when it came
	// from a pre-aggregated table. A probe rollup's buckets are all closed; the
	// anomaly census re-writes the day in progress on every maintenance pass,
	// so its last bucket is current as of that pass.
	Source string `json:"source"`
	// Clamped is true when the licence tier retains less than was asked for.
	Clamped bool `json:"clamped"`
	// RequestedDays is what the caller asked for, so a clamped response can
	// say by how much without the client re-parsing its own request.
	RequestedDays int `json:"requestedDays"`
}

// ProbeHistoryResponse is one probe's trend over the resolved window.
type ProbeHistoryResponse struct {
	ProbeID string                    `json:"probeId"`
	Window  HistoryWindowResponse     `json:"window"`
	Points  []history.ProbeTrendPoint `json:"points"`
}

// AnomalyHistoryResponse is the per-day anomaly count over the resolved
// window. Days with no anomaly are present with a zero count, so a client can
// draw the series without filling gaps itself.
type AnomalyHistoryResponse struct {
	Window HistoryWindowResponse     `json:"window"`
	Days   []history.AnomalyDayCount `json:"days"`
}

// handleProbeHistory serves GET /api/v1/history/probes/{probeId}.
func (s *Server) handleProbeHistory(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())

	probeID := r.PathValue("probeId")
	clientID, ok := s.callerClient(w, r)
	if !ok {
		return
	}
	window, ok := s.historyWindow(w, r, resolveHistoryWindow)
	if !ok {
		return
	}

	points, err := s.historyQueries.ProbeTrend(r.Context(), history.ProbeTrendQuery{
		ClientID: clientID,
		ProbeID:  probeID,
		From:     window.From,
		To:       window.To,
		Daily:    window.Resolution == historyResolutionDaily,
		Raw:      window.Source == historySourceRaw,
	})
	if err != nil {
		writeErr(w, r, internalErr(r, err, "errors.history.readFailed"))
		return
	}

	apierr.WriteJSON(w, r, logger, http.StatusOK, ProbeHistoryResponse{
		ProbeID: probeID,
		Window:  windowResponse(window),
		Points:  emptyIfNil(points),
	})
}

// handleAnomalyHistory serves GET /api/v1/history/anomalies.
//
// The daily census (ADR-0028) is retained under the DailyDays horizon, which
// is zero below Pro — so below Pro the same counts are derived from the live
// anomalies table over the days the raw horizon still covers, using the
// census's own "open on this day" predicate. The response shape does not
// change with the tier; only the window does.
func (s *Server) handleAnomalyHistory(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())

	window, ok := s.historyWindow(w, r, resolveAnomalyWindow)
	if !ok {
		return
	}

	// The window's last day is inclusive here: a day bucket is the whole day,
	// and the day in progress is one the caller wants to see.
	days, err := s.historyQueries.AnomalyCounts(r.Context(), window.From, window.To,
		window.Source == historySourceRaw)
	if err != nil {
		writeErr(w, r, internalErr(r, err, "errors.history.readFailed"))
		return
	}

	apierr.WriteJSON(w, r, logger, http.StatusOK, AnomalyHistoryResponse{
		Window: windowResponse(window),
		Days:   emptyIfNil(days),
	})
}

// telemetryHistoryHours is the one window the telemetry series answers: the
// last 24 hourly buckets, the hour in progress last, read raw. The cards draw it as a sparkline beside the live
// value (#325), and every tier's raw horizon covers a day, so there is no range
// to choose and no tier clamp to report.
const telemetryHistoryHours = 24

// TelemetryHistoryResponse is the selected interface's link, gateway and DNS
// health over the last day. Interface is empty when no interface is selected,
// and then Points is empty too.
type TelemetryHistoryResponse struct {
	Interface string                       `json:"interface"`
	From      time.Time                    `json:"from"`
	To        time.Time                    `json:"to"`
	Points    []history.TelemetryHourPoint `json:"points"`
}

// handleTelemetryHistory serves GET /api/v1/history/telemetry.
func (s *Server) handleTelemetryHistory(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())

	to := time.Now().UTC()
	resp := TelemetryHistoryResponse{
		From:   to.Truncate(time.Hour).Add(-(telemetryHistoryHours - 1) * time.Hour),
		To:     to,
		Points: []history.TelemetryHourPoint{},
	}
	if nm := s.netManager(); nm != nil {
		resp.Interface = nm.GetCurrentInterface()
	}
	if resp.Interface != "" {
		points, err := s.historyQueries.Telemetry(r.Context(), resp.Interface, resp.From, resp.To)
		if err != nil {
			writeErr(w, r, internalErr(r, err, "errors.history.readFailed"))
			return
		}
		resp.Points = emptyIfNil(points)
	}

	apierr.WriteJSON(w, r, logger, http.StatusOK, resp)
}

// windowResolver is how a series maps a requested duration onto what its own
// storage retains. The two series differ: probes have hourly and daily
// rollups, anomalies only a daily census.
type windowResolver func(time.Time, time.Duration, retention.TierHorizons) historyWindow

// historyWindow parses ?range= and resolves it against the licence tier's
// retention horizons, or writes the rejection and reports false.
func (s *Server) historyWindow(
	w http.ResponseWriter, r *http.Request, resolve windowResolver,
) (historyWindow, bool) {
	requested := defaultHistoryRange
	if raw := r.URL.Query().Get("range"); raw != "" {
		parsed, err := parseHistoryRange(raw)
		if err != nil {
			writeErr(
				w,
				r,
				localErr(
					r,
					apierr.InvalidInput,
					"errors.history.invalidRange",
					"errors.history.invalidRangeHint",
				).WithField("range"),
			)
			return historyWindow{}, false
		}
		requested = parsed
	}

	return resolve(time.Now().UTC(), requested,
		retention.HorizonsFor(s.effectiveTier())), true
}

// parseHistoryRange accepts a Go duration ("90m", "24h") or a whole number of
// days ("7d", "90d"), which [time.ParseDuration] does not. A range longer than
// the tier retains is NOT refused here: the tier horizon is the single clamp
// (#175's "degrade cleanly rather than erroring"), and the response says it
// clamped. Only a range that is not a positive duration is a bad request.
func parseHistoryRange(raw string) (time.Duration, error) {
	var d time.Duration
	if days, ok := parseDaySuffix(raw); ok {
		d = time.Duration(days) * hoursPerDay * time.Hour
	} else {
		parsed, err := time.ParseDuration(raw)
		if err != nil {
			return 0, err
		}
		d = parsed
	}
	if d <= 0 {
		return 0, errInvalidHistoryRange
	}
	return d, nil
}

// parseDaySuffix reads the "<n>d" form [time.ParseDuration] does not accept.
func parseDaySuffix(raw string) (int, bool) {
	if len(raw) < 2 || raw[len(raw)-1] != 'd' {
		return 0, false
	}
	days, err := strconv.Atoi(raw[:len(raw)-1])
	if err != nil {
		return 0, false
	}
	return days, true
}

// windowResponse maps the resolved window onto its wire shape.
func windowResponse(w historyWindow) HistoryWindowResponse {
	requestedDays := w.Days
	if w.Clamped {
		requestedDays = w.RequestedDays
	}
	return HistoryWindowResponse{
		From:          w.From,
		To:            w.To,
		Days:          w.Days,
		Resolution:    w.Resolution,
		Source:        w.Source,
		Clamped:       w.Clamped,
		RequestedDays: requestedDays,
	}
}

// emptyIfNil keeps an empty series `[]` on the wire rather than `null`, so a
// client never has to distinguish "no data" from "no field".
func emptyIfNil[T any](v []T) []T {
	if v == nil {
		return []T{}
	}
	return v
}
