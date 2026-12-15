package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/foundation/pkg/httpserver"

	"github.com/MustardSeedNetworks/seed/internal/config"
)

// certServer returns a server whose active certificate is one generated for
// opts, as the listener would on first launch.
func certServer(t *testing.T, opts httpserver.CertOptions) *Server {
	t.Helper()
	dir := t.TempDir()
	if _, err := httpserver.EnsureCertificate(nil,
		filepath.Join(dir, httpserver.DefaultCertFileName), filepath.Join(dir, "server.key"), opts); err != nil {
		t.Fatalf("EnsureCertificate: %v", err)
	}
	s, err := NewServer(Deps{Config: config.DefaultConfig(), ConfigPath: "seed.json", CertDir: dir})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	return s
}

func getCertificate(s *Server, format string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/api/v1/certificate?format="+format, http.NoBody)
	w := httptest.NewRecorder()
	s.handleCertificateDownload(w, req)
	return w
}

func TestHandleCertificateDownloadServesSeedsCertificate(t *testing.T) {
	s := certServer(t, SelfSignedCertOptions())
	tests := []struct {
		format   string
		wantType string
		wantFile string
		wantBody string
	}{
		{"macos", "application/x-apple-aspen-config", "seed.mobileconfig", "com.apple.security.root"},
		{"crt", "application/x-x509-ca-cert", "seed.crt", "-----BEGIN CERTIFICATE-----"},
	}
	for _, tt := range tests {
		t.Run(tt.format, func(t *testing.T) {
			w := getCertificate(s, tt.format)
			if w.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200; body %s", w.Code, w.Body)
			}
			h := w.Header()
			if h.Get("Content-Type") != tt.wantType {
				t.Errorf("Content-Type = %q, want %q", h.Get("Content-Type"), tt.wantType)
			}
			if !strings.Contains(h.Get("Content-Disposition"), tt.wantFile) {
				t.Errorf("Content-Disposition = %q, want %q", h.Get("Content-Disposition"), tt.wantFile)
			}
			if h.Get("Cache-Control") != "no-store" {
				t.Errorf("Cache-Control = %q, want no-store", h.Get("Cache-Control"))
			}
			if !strings.Contains(w.Body.String(), tt.wantBody) {
				t.Errorf("body does not contain %q", tt.wantBody)
			}
		})
	}
}

func TestHandleCertificateDownloadRefusals(t *testing.T) {
	seeds := certServer(t, SelfSignedCertOptions())
	foreign := certServer(t, httpserver.CertOptions{CommonName: "Someone Else", DNSNames: []string{"example.test"}})
	missing, err := NewServer(Deps{Config: config.DefaultConfig(), ConfigPath: "seed.json", CertDir: t.TempDir()})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	tests := []struct {
		name       string
		server     *Server
		format     string
		wantStatus int
		wantCode   string
		wantField  string
	}{
		{"no format", seeds, "", http.StatusBadRequest, "invalid_input", "format"},
		{"unknown format", seeds, "pfx", http.StatusBadRequest, "invalid_input", "format"},
		{"a certificate Seed did not generate", foreign, "crt", http.StatusUnprocessableEntity, "precondition", ""},
		{"no certificate yet", missing, "crt", http.StatusInternalServerError, "internal", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := getCertificate(tt.server, tt.format)
			if w.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d; body %s", w.Code, tt.wantStatus, w.Body)
			}
			var body struct {
				Code  string `json:"code"`
				Field string `json:"field"`
			}
			if decodeErr := json.Unmarshal(w.Body.Bytes(), &body); decodeErr != nil {
				t.Fatalf("decode error body %q: %v", w.Body, decodeErr)
			}
			if body.Code != tt.wantCode || body.Field != tt.wantField {
				t.Errorf("error = %+v, want code %q field %q", body, tt.wantCode, tt.wantField)
			}
		})
	}
}
