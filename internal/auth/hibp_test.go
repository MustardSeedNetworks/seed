package auth_test

// Test doubles for the HIBP k-anonymity range API.

import (
	"crypto/sha1" // #nosec G505 -- HIBP API contractually requires SHA-1; not used as a security primitive.
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// sha1Hex returns the uppercase hex SHA-1 of the given input.
// Mirrors the helper inside hibp.go (kept private there).
func sha1Hex(s string) string {
	sum := sha1.Sum([]byte(s)) // #nosec G401 -- HIBP API contract.
	return strings.ToUpper(hex.EncodeToString(sum[:]))
}

// hibpServer returns an [httptest.Server] that responds with a single
// entry matching the SHA-1 suffix of `password` with the given count.
// All other requests get a 200 with an empty body.
func hibpServer(t *testing.T, password string, count int) *httptest.Server {
	t.Helper()
	full := sha1Hex(password)
	wantPrefix := full[:5]
	wantSuffix := full[5:]

	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPrefix := strings.TrimPrefix(r.URL.Path, "/")
		// HIBP requires a User-Agent. Reject if missing.
		if r.Header.Get("User-Agent") == "" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if !strings.EqualFold(gotPrefix, wantPrefix) {
			// Different prefix: return some padding-style noise.
			_, _ = fmt.Fprint(w, "0000000000000000000000000000000000A:0\r\n")
			return
		}
		// Real entry + a padding line.
		_, _ = fmt.Fprintf(w, "%s:%d\r\n", wantSuffix, count)
		_, _ = fmt.Fprint(w, "0000000000000000000000000000000000B:0\r\n")
	}))
}
