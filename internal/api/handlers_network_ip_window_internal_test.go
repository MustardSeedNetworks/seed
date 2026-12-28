package api

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/ifaddress"
)

// An address change can take longer than the server gives other requests.
func TestAnAddressChangeOutlastsTheServersLimits(t *testing.T) {
	t.Parallel()
	if least := 2 * ifaddress.AnswerTimeout; addressChangeWindow <= least {
		t.Errorf("the page waits %s, the helper may take %s", addressChangeWindow, least)
	}
	for name, http2 := range map[string]bool{"HTTP/1.1": false, "HTTP/2.0": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			// The limits also hold for the TLS handshake, which a busy machine can take a while over.
			const limit = time.Second
			server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = io.Copy(io.Discard, r.Body)
				// The server's limits, set here: as its own they would also count the
				// handshake, which takes longer on a busy runner.
				limits, soon := http.NewResponseController(w), time.Now().Add(limit)
				if err := errors.Join(limits.SetReadDeadline(soon), limits.SetWriteDeadline(soon)); err != nil {
					t.Error(err)
				}
				waitForAddressChange(w, r)
				time.Sleep(3 * limit)
				_, _ = io.WriteString(w, r.Proto)
			}))
			server.EnableHTTP2 = http2
			server.StartTLS()
			t.Cleanup(server.Close)
			request, err := http.NewRequestWithContext(t.Context(), http.MethodPut, server.URL, http.NoBody)
			if err != nil {
				t.Fatal(err)
			}
			answer, err := server.Client().Do(request)
			if err != nil {
				t.Fatalf("no answer: %v", err)
			}
			defer func() { _ = answer.Body.Close() }()
			if body, readErr := io.ReadAll(answer.Body); readErr != nil || string(body) != name {
				t.Errorf("the answer is %q, %v", body, readErr)
			}
		})
	}
}
