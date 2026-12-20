package api

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/fleet"
)

func TestFleetSiblingsRequiresSession(t *testing.T) {
	s := ssoGateServer(t)

	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, httptest.NewRequest(http.MethodGet, fleet.SiblingsPath, http.NoBody))
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated status = %d, want %d", w.Code, http.StatusUnauthorized)
	}
}

func TestFleetSiblingsServesAnyRole(t *testing.T) {
	s := ssoGateServer(t)

	for _, role := range []string{"viewer", "operator", "admin"} {
		t.Run(role, func(t *testing.T) {
			// The server stamps the listener address on a real connection.
			req := authedRequest(t, s, http.MethodGet, fleet.SiblingsPath, role, "")
			local := &net.TCPAddr{IP: net.IPv4(192, 0, 2, 1), Port: 8443}
			req = req.WithContext(context.WithValue(req.Context(), http.LocalAddrContextKey, net.Addr(local)))
			w := httptest.NewRecorder()
			s.Handler().ServeHTTP(w, req)
			if w.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d: %s", w.Code, http.StatusOK, w.Body)
			}
			var body map[string]any
			if err := json.NewDecoder(w.Body).Decode(&body); err != nil {
				t.Fatalf("decode: %v", err)
			}
			if _, ok := body["siblings"].([]any); !ok {
				t.Fatal("siblings missing from response")
			}
		})
	}
}
