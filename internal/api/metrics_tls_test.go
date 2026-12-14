package api_test

// metrics_tls_test.go drives GET /api/v1/metrics through the production chain
// the way a Prometheus scraper does: a viewer-scoped personal-access token in
// the Authorization header, no cookie, no CSRF token.

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/license"
)

func TestMetricsScrape(t *testing.T) {
	s := newTLSSession(t)
	s.startProTrial(t)
	s.stepLogin(t)
	csrfToken := s.stepFetchCSRF(t)
	pat := s.mintPAT(t, csrfToken, "viewer")

	t.Run("a viewer token scrapes the text format", func(t *testing.T) {
		resp := s.getWithBearer(t, "/api/v1/metrics", pat)
		if resp.status != http.StatusOK {
			t.Fatalf("GET /metrics = %d, want 200: %s", resp.status, resp.body)
		}
		if ct := resp.header.Get("Content-Type"); ct != "text/plain; version=0.0.4; charset=utf-8" {
			t.Errorf("Content-Type = %q", ct)
		}
		body := string(resp.body)
		for _, want := range []string{
			"# TYPE seed_probe_up gauge\n",
			`seed_scrape_source_up{source="probes"} 1` + "\n",
			`seed_scrape_source_up{source="alerts"} 1` + "\n",
			`seed_alerts_open{severity="critical",state="active"} 0` + "\n",
			"seed_discovered_devices ",
		} {
			if !strings.Contains(body, want) {
				t.Errorf("scrape lacks %q:\n%s", want, body)
			}
		}
	})

	t.Run("no credential is refused", func(t *testing.T) {
		if resp := s.getWithBearer(t, "/api/v1/metrics", ""); resp.status != http.StatusUnauthorized {
			t.Errorf("GET /metrics with no credential = %d, want 401", resp.status)
		}
	})

	t.Run("an unknown token is refused", func(t *testing.T) {
		if resp := s.getWithBearer(t, "/api/v1/metrics", bogusPAT); resp.status != http.StatusUnauthorized {
			t.Errorf("GET /metrics with an unminted PAT = %d, want 401", resp.status)
		}
	})

	t.Run("it is a read: other methods are refused", func(t *testing.T) {
		status, _ := s.doWithBearer(t, http.MethodPost, "/api/v1/metrics", nil, pat)
		if status != http.StatusMethodNotAllowed {
			t.Errorf("POST /metrics = %d, want 405", status)
		}
	})
}

// The export is licensed with the REST API: a signed-in session below Pro
// is refused even though it could read the JSON the numbers come from.
func TestMetricsNeedsRESTAPIFeature(t *testing.T) {
	s := newTLSSession(t)
	mgr, err := license.NewManagerWithDir(t.TempDir())
	if err != nil {
		t.Fatalf("license manager: %v", err)
	}
	s.server.SetLicenseManagerForTest(mgr)
	s.stepLogin(t)

	status, body := s.do(t, http.MethodGet, "/api/v1/metrics", nil, "")
	if status != http.StatusUnprocessableEntity || !strings.Contains(string(body), "rest_api") {
		t.Fatalf("GET /metrics on Free = %d, want 422 naming rest_api: %s", status, body)
	}
}

type scrapeResponse struct {
	status int
	header http.Header
	body   []byte
}

// getWithBearer is a scraper's request: GET with an Authorization header (none
// when bearer is empty) and no cookie jar.
func (s *tlsSession) getWithBearer(t *testing.T, path, bearer string) scrapeResponse {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, s.baseURL+path, http.NoBody)
	if err != nil {
		t.Fatalf("build GET %s: %v", path, err)
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	client := &http.Client{Transport: trustedTransport(t), Timeout: s.client.Timeout}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("GET %s: %v", path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read GET %s body: %v", path, err)
	}
	return scrapeResponse{status: resp.StatusCode, header: resp.Header, body: body}
}
