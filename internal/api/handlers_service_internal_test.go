package api

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/foundation/pkg/buildinfo"
)

const restartPath = APIVersionPrefix + "/service/restart"

// restartPending reports whether a restart request is waiting for the
// process loop, without consuming one that is not there.
func restartPending(s *Server) bool {
	select {
	case <-s.RestartRequested():
		return true
	default:
		return false
	}
}

// TestServiceRestartIsForAnAdministratorWhoReEnteredThePassword pins D-SEED-126:
// restarting Seed takes the admin role and a step-up, and only an accepted
// request reaches the process loop.
func TestServiceRestartIsForAnAdministratorWhoReEnteredThePassword(t *testing.T) {
	tests := []struct {
		name       string
		user       string
		stepUp     bool
		wantStatus int
	}{
		{name: "admin with a step-up", user: "admin", stepUp: true, wantStatus: http.StatusAccepted},
		{name: "admin without a step-up", user: "admin", wantStatus: http.StatusForbidden},
		{name: "operator with a step-up", user: "oper", stepUp: true, wantStatus: http.StatusForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, _ := stepUpServer(t)
			req := newSessions(s).request(t, http.MethodPost, restartPath, tt.user, "")
			if tt.stepUp {
				req = withStepUp(t, s, req, tt.user)
			}

			w := serveRouted(s, req)

			if w.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d: %s", w.Code, tt.wantStatus, w.Body)
			}
			if got, want := restartPending(s), tt.wantStatus == http.StatusAccepted; got != want {
				t.Errorf("restart requested = %v, want %v", got, want)
			}
		})
	}
}

// TestServiceRestartAnswersWithTheStartedAtVersionReports pins the contract
// the UI waits on: the 202 names this run's startedAt, the one /__version
// reports until the restarted daemon answers.
func TestServiceRestartAnswersWithTheStartedAtVersionReports(t *testing.T) {
	s, _ := stepUpServer(t)
	s.startedAt = time.Date(2026, 12, 15, 8, 0, 0, 0, time.UTC)

	w := serveRouted(s, withStepUp(t, s, newSessions(s).request(t, http.MethodPost, restartPath, "admin", ""), "admin"))
	if w.Code != http.StatusAccepted {
		t.Fatalf("restart status = %d: %s", w.Code, w.Body)
	}
	var accepted ServiceRestartResponse
	if err := json.Unmarshal(w.Body.Bytes(), &accepted); err != nil {
		t.Fatalf("decode restart: %v", err)
	}

	v := serveRouted(s, newSessions(s).request(t, http.MethodGet, "/__version", "admin", ""))
	var version map[string]any
	if err := json.Unmarshal(v.Body.Bytes(), &version); err != nil {
		t.Fatalf("decode /__version: %v", err)
	}

	want := buildinfo.StartedAt(s.startedAt)
	if accepted.StartedAt != want || version[buildinfo.StartedAtKey] != want {
		t.Errorf("restart startedAt %q, /__version %v, want both %q",
			accepted.StartedAt, version[buildinfo.StartedAtKey], want)
	}
}

// TestRequestRestartTwiceIsOneRequest keeps a double click from queuing two
// restarts or blocking the second handler.
func TestRequestRestartTwiceIsOneRequest(t *testing.T) {
	s, _ := stepUpServer(t)
	s.RequestRestart()
	s.RequestRestart()
	if !restartPending(s) {
		t.Fatal("no restart requested")
	}
	if restartPending(s) {
		t.Fatal("a second restart was queued")
	}
}
