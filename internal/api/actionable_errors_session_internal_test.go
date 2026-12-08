// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/foundation/pkg/apierr"

	"github.com/MustardSeedNetworks/seed/internal/deviceconfig"
	"github.com/MustardSeedNetworks/seed/internal/devicegroups"
	"github.com/MustardSeedNetworks/seed/internal/polling"
	"github.com/MustardSeedNetworks/seed/internal/polling/credentials"
)

type sessionWant struct {
	status int
	code   apierr.Code
	field  string
}

func decodeSessionErr(t *testing.T, w *httptest.ResponseRecorder) apierr.Body {
	t.Helper()
	var b apierr.Body
	if err := json.Unmarshal(w.Body.Bytes(), &b); err != nil {
		t.Fatalf("decode %q: %v", w.Body.String(), err)
	}
	return b
}

func assertSessionActionable(t *testing.T, w *httptest.ResponseRecorder, want sessionWant) apierr.Body {
	t.Helper()
	b := decodeSessionErr(t, w)
	if w.Code != want.status || b.Code != want.code || b.Field != want.field {
		t.Errorf("got %d %s field=%q, want %d %s field=%q; body=%s",
			w.Code, b.Code, b.Field, want.status, want.code, want.field, w.Body.String())
	}
	if b.Message == "" || b.Hint == "" {
		t.Errorf("message and hint must both be set: %+v", b)
	}
	return b
}

func TestDomainErrorWritersAreActionable(t *testing.T) {
	t.Parallel()
	req := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
	cases := []struct {
		name  string
		write func(http.ResponseWriter, *http.Request, error)
		err   error
		want  sessionWant
	}{
		{
			"group invalid", writeDeviceGroupError, &devicegroups.ValidationError{Msg: "name is required"},
			sessionWant{http.StatusBadRequest, apierr.InvalidInput, ""},
		},
		{
			"group missing", writeDeviceGroupError, devicegroups.ErrNotFound,
			sessionWant{http.StatusNotFound, apierr.NotFound, ""},
		},
		{
			"group member", writeDeviceGroupError, devicegroups.ErrUnknownMember,
			sessionWant{http.StatusBadRequest, apierr.InvalidInput, "members"},
		},
		{
			"group name taken", writeDeviceGroupError, devicegroups.ErrNameTaken,
			sessionWant{http.StatusConflict, apierr.Conflict, "name"},
		},
		{
			"group in use", writeDeviceGroupError, devicegroups.ErrInUse,
			sessionWant{http.StatusConflict, apierr.Conflict, ""},
		},
		{
			"group db closed", writeDeviceGroupError, devicegroups.ErrUnavailable,
			sessionWant{http.StatusServiceUnavailable, apierr.Unavailable, ""},
		},
		{
			"group internal", writeDeviceGroupError, errors.New("disk on fire"),
			sessionWant{http.StatusInternalServerError, apierr.Internal, ""},
		},
		{
			"credential invalid", writeCredentialError,
			credentials.ValidationError{Msg: "name is required"},
			sessionWant{http.StatusBadRequest, apierr.InvalidInput, ""},
		},
		{
			"credential missing", writeCredentialError, credentials.ErrNotFound,
			sessionWant{http.StatusNotFound, apierr.NotFound, ""},
		},
		{
			"credential referenced", writeCredentialError, credentials.ErrInUse,
			sessionWant{http.StatusConflict, apierr.Conflict, ""},
		},
		{
			"credential unavailable", writeCredentialError, credentials.ErrUnavailable,
			sessionWant{http.StatusServiceUnavailable, apierr.Unavailable, ""},
		},
		{
			"credential unknown to poller", writeCredentialError, polling.ErrCredentialsNotFound,
			sessionWant{http.StatusNotFound, apierr.NotFound, ""},
		},
		{
			"credential internal", writeCredentialError, errors.New("boom"),
			sessionWant{http.StatusInternalServerError, apierr.Internal, ""},
		},
		{
			"backup invalid", writeDeviceConfigError,
			deviceconfig.ValidationError{Msg: "host is required"},
			sessionWant{http.StatusBadRequest, apierr.InvalidInput, ""},
		},
		{
			"backup missing", writeDeviceConfigError, deviceconfig.ErrNotFound,
			sessionWant{http.StatusNotFound, apierr.NotFound, ""},
		},
		{
			"backup plan spent", writeDeviceConfigError, deviceconfig.ErrPlanSpent,
			sessionWant{http.StatusConflict, apierr.Conflict, ""},
		},
		{
			"backup unavailable", writeDeviceConfigError, deviceconfig.ErrUnavailable,
			sessionWant{http.StatusServiceUnavailable, apierr.Unavailable, ""},
		},
		{
			"backup internal", writeDeviceConfigError, errors.New("boom"),
			sessionWant{http.StatusInternalServerError, apierr.Internal, ""},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			w := httptest.NewRecorder()
			tc.write(w, req, tc.err)
			assertSessionActionable(t, w, tc.want)
			if strings.Contains(w.Body.String(), "boom") || strings.Contains(w.Body.String(), "disk on fire") {
				t.Errorf("internal cause leaked to the client: %s", w.Body.String())
			}
		})
	}
}

func TestWriteHashBusySetsRetryAfter(t *testing.T) {
	t.Parallel()
	w := httptest.NewRecorder()
	writeHashBusy(w, httptest.NewRequest(http.MethodPost, "/", http.NoBody))
	b := assertSessionActionable(t, w, sessionWant{http.StatusTooManyRequests, apierr.RateLimited, ""})
	if got := w.Header().Get("Retry-After"); got != "5" || b.RetryAfter != 5 {
		t.Errorf("Retry-After header=%q body=%d, want 5", got, b.RetryAfter)
	}
}

func TestNullOriginForbiddenIsActionable(t *testing.T) {
	t.Parallel()
	h := corsMiddleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	req := httptest.NewRequest(http.MethodPost, "/", http.NoBody)
	req.Header.Set("Origin", "null")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	assertSessionActionable(t, w, sessionWant{http.StatusForbidden, apierr.PermissionDenied, ""})
}

func TestMintTokenInputErrorsNameTheField(t *testing.T) {
	t.Parallel()
	s, mgr, _ := apiTokenTestSetup(t)
	if res := mgr.StartTrial(); !res.Success {
		t.Fatalf("StartTrial: %s", res.Message)
	}
	cases := []struct {
		name string
		body string
		want sessionWant
	}{
		{"blank name", `{"name":"  "}`, sessionWant{http.StatusBadRequest, apierr.InvalidInput, "name"}},
		{
			"long name",
			`{"name":"` + strings.Repeat("a", 65) + `"}`,
			sessionWant{http.StatusBadRequest, apierr.InvalidInput, "name"},
		},
		{"bad scope", `{"name":"ci","scope":"root"}`, sessionWant{http.StatusBadRequest, apierr.InvalidInput, "scope"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			req := newAuthedRequest(http.MethodPost, APIVersionPrefix+"/tokens", []byte(tc.body), "alice")
			w := httptest.NewRecorder()
			s.handleAPITokens(w, req)
			assertSessionActionable(t, w, tc.want)
		})
	}
}

func TestMintTokenWithoutSessionIsUnauthenticated(t *testing.T) {
	t.Parallel()
	s, _, _ := apiTokenTestSetup(t)
	w := httptest.NewRecorder()
	s.handleAPITokens(w, httptest.NewRequest(http.MethodPost, APIVersionPrefix+"/tokens", strings.NewReader(`{}`)))
	assertSessionActionable(t, w, sessionWant{http.StatusUnauthorized, apierr.Unauthenticated, ""})
}
