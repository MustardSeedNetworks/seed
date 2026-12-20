package api_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/api"
)

func TestHandleBuildVersionGET(t *testing.T) {
	server := api.NewTestServer()
	defer server.Close()

	req := httptest.NewRequest(http.MethodGet, "/__version", http.NoBody)
	w := httptest.NewRecorder()
	server.HandleBuildVersion(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
	}

	var body map[string]string
	if err := json.NewDecoder(w.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	for _, key := range []string{"product", "version", "commit", "buildTime", "uiBuildHash"} {
		if body[key] == "" {
			t.Errorf("response missing or empty field %q (got %#v)", key, body)
		}
	}
	// A launcher probing a port tells the products apart by this field.
	if body["product"] != "seed" {
		t.Errorf("product = %q, want seed", body["product"])
	}

	if body["product"] != "seed" {
		t.Errorf("product = %q, want seed", body["product"])
	}

	// tlsFingerprint must always be present for a stable response shape. The
	// in-process handler test has not started the production TLS listener, so
	// no active certificate path has been selected yet.
	if _, ok := body["tlsFingerprint"]; !ok {
		t.Errorf("response missing tlsFingerprint field (got %#v)", body)
	}
}

func TestHandleBuildVersionMethodNotAllowed(t *testing.T) {
	server := api.NewTestServer()
	defer server.Close()

	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete} {
		t.Run(method, func(t *testing.T) {
			req := httptest.NewRequest(method, "/__version", http.NoBody)
			w := httptest.NewRecorder()
			server.HandleBuildVersion(w, req)

			if w.Code != http.StatusMethodNotAllowed {
				t.Errorf("status = %d, want %d", w.Code, http.StatusMethodNotAllowed)
			}
		})
	}
}
