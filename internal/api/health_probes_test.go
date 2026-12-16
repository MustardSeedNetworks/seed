package api_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	api "github.com/MustardSeedNetworks/seed/internal/api"
	"github.com/MustardSeedNetworks/seed/internal/app"
	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/database/dbtest"
	"github.com/MustardSeedNetworks/seed/internal/testutil"
)

func newProbeMux(t *testing.T, db *database.DB) http.Handler {
	t.Helper()
	configPath := filepath.Join(t.TempDir(), "config.json")
	cfg := testutil.NewConfigBuilder().WithPort(8080).Build()
	if err := cfg.Save(configPath); err != nil {
		t.Fatalf("save config: %v", err)
	}
	deps := api.Deps{Config: cfg, ConfigPath: configPath}
	if db != nil {
		deps.Persistence = app.NewPersistence(db)
	}
	return api.MustNewServer(t, deps).Handler()
}

func openProbeDB(t *testing.T) *database.DB {
	t.Helper()
	db, err := database.Open(dbtest.Path(t))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

type probeBody struct {
	Status string `json:"status"`
	Checks map[string]struct {
		Status string `json:"status"`
		Error  string `json:"error"`
	} `json:"checks"`
}

func probe(t *testing.T, db *database.DB, method, path string) (int, probeBody) {
	t.Helper()
	rec := httptest.NewRecorder()
	// No credentials: the probes are public.
	newProbeMux(t, db).ServeHTTP(rec, httptest.NewRequest(method, path, http.NoBody))
	var body probeBody
	if rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode %s %s body %q: %v", method, path, rec.Body, err)
		}
	}
	return rec.Code, body
}

func TestHealthLive(t *testing.T) {
	tests := []struct {
		name       string
		withDB     bool
		method     string
		wantCode   int
		wantStatus string
	}{
		{name: "GET", withDB: true, method: http.MethodGet, wantCode: http.StatusOK, wantStatus: "ok"},
		{name: "GET without database", method: http.MethodGet, wantCode: http.StatusOK, wantStatus: "ok"},
		{name: "HEAD", withDB: true, method: http.MethodHead, wantCode: http.StatusOK},
		{name: "POST", withDB: true, method: http.MethodPost, wantCode: http.StatusMethodNotAllowed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var db *database.DB
			if tt.withDB {
				db = openProbeDB(t)
			}
			code, body := probe(t, db, tt.method, "/health/live")
			if code != tt.wantCode {
				t.Fatalf("status = %d, want %d", code, tt.wantCode)
			}
			if tt.wantStatus != "" && body.Status != tt.wantStatus {
				t.Errorf("status field = %q, want %q", body.Status, tt.wantStatus)
			}
		})
	}
}

func TestHealthReady(t *testing.T) {
	closedDB := openProbeDB(t)
	if err := closedDB.Close(); err != nil {
		t.Fatalf("close db: %v", err)
	}
	tests := []struct {
		name       string
		db         *database.DB
		method     string
		wantCode   int
		wantStatus string
		wantDB     string
	}{
		{
			name: "ready", db: openProbeDB(t), method: http.MethodGet,
			wantCode: http.StatusOK, wantStatus: "ready", wantDB: "ok",
		},
		{
			name: "not ready when the database is closed", db: closedDB, method: http.MethodGet,
			wantCode: http.StatusServiceUnavailable, wantStatus: "not_ready", wantDB: "error",
		},
		{
			name: "not ready without a database", method: http.MethodGet,
			wantCode: http.StatusServiceUnavailable, wantStatus: "not_ready", wantDB: "error",
		},
		{name: "DELETE", db: openProbeDB(t), method: http.MethodDelete, wantCode: http.StatusMethodNotAllowed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, body := probe(t, tt.db, tt.method, "/health/ready")
			if code != tt.wantCode {
				t.Fatalf("status = %d, want %d", code, tt.wantCode)
			}
			if body.Status != tt.wantStatus && tt.wantStatus != "" {
				t.Errorf("status field = %q, want %q", body.Status, tt.wantStatus)
			}
			if tt.wantDB == "" {
				return
			}
			got := body.Checks["database"]
			if got.Status != tt.wantDB {
				t.Errorf("database check = %q, want %q", got.Status, tt.wantDB)
			}
			if got.Error != "" && got.Error != "database unavailable" {
				t.Errorf("database error leaks detail: %q", got.Error)
			}
		})
	}
}
