// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
)

// TestMFAEnrolmentRequiresCSRFThroughTheRealChain pins the server half of the
// MFA-enrolment defect. The pre-session login routes are CSRF-exempt (#2391),
// but the *enrolment* routes are not and must not be: they run under a live
// session, so a cross-site page could ride the operator's cookie and enrol its
// own second factor. The MFA suite could not see this: it drove a handler
// that stopped at the JWT middleware and omitted CSRF entirely. That suite now drives Handler() too — the chain production serves —
// so this test pins the routes and that one covers the flows through them.
func TestMFAEnrolmentRequiresCSRFThroughTheRealChain(t *testing.T) {
	enrolment := []string{
		APIVersionPrefix + "/auth/totp/setup",
		APIVersionPrefix + "/auth/totp/verify",
		APIVersionPrefix + "/auth/totp/disable",
		APIVersionPrefix + "/auth/webauthn/register/begin",
		APIVersionPrefix + "/auth/webauthn/register/finish",
		APIVersionPrefix + "/auth/webauthn/credentials/AAAA/rename",
	}

	for _, path := range enrolment {
		t.Run(path, func(t *testing.T) {
			s := csrfEndpointServer(t)
			bearer := s.TestAccessToken(t, "admin")

			req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{}`))
			req.Header.Set("Authorization", "Bearer "+bearer)
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			s.Handler().ServeHTTP(w, req)

			if w.Code != http.StatusForbidden {
				t.Fatalf("POST %s without a CSRF token = %d, want 403; the enrolment route is not protected",
					path, w.Code)
			}

			// With the token the request clears CSRF and reaches the handler,
			// so whatever it answers it is no longer a CSRF refusal. The status
			// alone cannot tell: verify and disable answer a wrong factor with
			// their own 403 (#2731), so the refusal is identified by its code.
			token := fetchCSRFToken(t, s, bearer)
			req = httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{}`))
			req.Header.Set("Authorization", "Bearer "+bearer)
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("X-Csrf-Token", token)
			w = httptest.NewRecorder()
			s.Handler().ServeHTTP(w, req)

			var body apierr.Body
			if decodeErr := json.NewDecoder(w.Body).Decode(&body); decodeErr != nil {
				t.Fatalf("POST %s with a valid CSRF token: decode body: %v", path, decodeErr)
			}
			// Factor changes also need a step-up; that refusal names its
			// header and comes after CSRF.
			if body.Code == apierr.PermissionDenied && body.Field != stepUpHeader {
				t.Fatalf("POST %s with a valid CSRF token was refused by CSRF: %d %+v", path, w.Code, body)
			}
		})
	}
}
