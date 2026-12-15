package api

import (
	"net/http"

	"github.com/MustardSeedNetworks/foundation/pkg/apierr"
	"github.com/MustardSeedNetworks/foundation/pkg/buildinfo"

	"github.com/MustardSeedNetworks/seed/internal/auth"
	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// ServiceRestartResponse answers an accepted restart. StartedAt is when the
// running daemon started; the client polls /__version until its startedAt
// differs, which is the restarted daemon answering.
type ServiceRestartResponse struct {
	StartedAt string `json:"startedAt"`
}

// handleServiceRestart restarts Seed for an administrator who has re-entered
// their password (requireStepUp, ADR 0036). It answers before the restart
// begins: the graceful shutdown drains this response first. Sessions survive,
// because the signing key is on disk; step-ups and CSRF tokens do not.
func (s *Server) handleServiceRestart(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	logger.InfoContext(r.Context(), "Restart requested by an administrator",
		"event", "service.restart_requested", "username", auth.UsernameFromContext(r.Context()))
	apierr.WriteJSON(w, r, logger, http.StatusAccepted, ServiceRestartResponse{
		StartedAt: buildinfo.StartedAt(s.startedAt),
	})
	s.RequestRestart()
}

// RequestRestart asks the process loop that runs this server to restart it:
// shut down gracefully, then start again. On macOS and Linux the process
// re-executes itself in place, so the service manager sees no restart; the
// Windows service runs Seed again inside the service. A second request while
// one is pending is the same request.
func (s *Server) RequestRestart() {
	select {
	case s.restart <- struct{}{}:
	default:
	}
}

// RestartRequested delivers a value when an administrator asked for a restart.
func (s *Server) RestartRequested() <-chan struct{} { return s.restart }
