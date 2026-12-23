package checkers_test

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/probe"
	"github.com/MustardSeedNetworks/seed/internal/probe/checkers"
)

// A redirect to another server, or another port of the same one, must not take
// the credentials along, and one on the same server must.
func TestRedirectsKeepCredentialsHome(t *testing.T) {
	t.Parallel()
	for path, checker := range map[string]probe.Checker{
		"":          checkers.NewHTTPChecker(inTheClear),
		"/launch":   checkers.NewLTIChecker(inTheClear),
		"/metadata": checkers.NewFHIRChecker(inTheClear),
	} {
		t.Run(checker.Kind(), func(t *testing.T) {
			t.Parallel()
			var mu sync.Mutex
			seen := map[string]string{}
			answer := func(name string) http.HandlerFunc {
				return func(w http.ResponseWriter, r *http.Request) {
					mu.Lock()
					defer mu.Unlock()
					seen[name] = r.Header.Get("Authorization")
					_, _ = w.Write([]byte(validCapabilityStatement()))
				}
			}
			other := httptest.NewServer(answer("other"))
			defer other.Close()
			mux := http.NewServeMux()
			mux.Handle("/away"+path, http.RedirectHandler(other.URL+"/x", http.StatusFound))
			mux.Handle("/near"+path, http.RedirectHandler("/home", http.StatusFound))
			mux.HandleFunc("/home", answer("home"))
			home := httptest.NewServer(mux)
			defer home.Close()

			target := func(name string) string {
				if checker.Kind() == probe.KindLTI {
					return home.URL + name + path
				}
				return home.URL + name
			}
			for _, name := range []string{"/away", "/near"} {
				result := checker.Run(t.Context(), probe.Probe{
					Kind: checker.Kind(), Target: target(name),
					Params: []byte(`{"auth_type":"bearer","bearer_token":"t","follow_redirects":true}`),
				})
				require.True(t, result.Success, "%s: %s", name, result.Error)
			}
			mu.Lock()
			defer mu.Unlock()
			require.Equal(t, map[string]string{"other": "", "home": "Bearer t"}, seen)
		})
	}
}
