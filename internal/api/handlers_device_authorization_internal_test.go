package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

const (
	authorizedMAC           = "02:00:00:00:00:0A"
	deviceAuthorizationPath = "/api/v1/security/devices/" + authorizedMAC + "/authorization"
)

func serveAs(s *Server, req *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, req)
	return w
}

func TestDeviceAuthorizationWriteIsGated(t *testing.T) {
	s := ssoGateServer(t)
	const body = `{"class":"unauthorized"}`

	w := serveAs(s, authedRequest(t, s, http.MethodPut, deviceAuthorizationPath, "viewer", body))
	require.Equal(t, http.StatusForbidden, w.Code, "a viewer classed a device: %s", w.Body)

	forged := authedRequest(t, s, http.MethodPut, deviceAuthorizationPath, "operator", body)
	forged.Header.Del("X-Csrf-Token")
	w = serveAs(s, forged)
	require.Equal(t, http.StatusForbidden, w.Code, "a write without a CSRF token was taken: %s", w.Body)

	require.Empty(t, listAuthorizations(t, s, "viewer"))
}

func TestDeviceAuthorizationRoundTrip(t *testing.T) {
	s := ssoGateServer(t)
	put := func(path, body string) *httptest.ResponseRecorder {
		return serveAs(s, authedRequest(t, s, http.MethodPut, path, "operator", body))
	}

	w := put(deviceAuthorizationPath, `{"class":"unauthorized"}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body)
	list := listAuthorizations(t, s, "viewer")
	require.Len(t, list, 1)
	require.Equal(t, authorizedMAC, list[0].MAC)
	require.Equal(t, "unauthorized", list[0].Class)
	require.Equal(t, "operator", list[0].SetBy)

	for name, tc := range map[string]struct{ path, body, field string }{
		"a class that does not exist": {deviceAuthorizationPath, `{"class":"trusted"}`, "class"},
		"an address that is not a MAC": {
			"/api/v1/security/devices/10.0.0.10/authorization", `{"class":"flagged"}`, "mac",
		},
	} {
		w = put(tc.path, tc.body)
		require.Equal(t, http.StatusBadRequest, w.Code, name)
		require.Contains(t, w.Body.String(), `"`+tc.field+`"`, name)
	}

	w = put(deviceAuthorizationPath, `{"class":"unknown"}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body)
	require.Empty(t, listAuthorizations(t, s, "viewer"))
}

func listAuthorizations(t *testing.T, s *Server, user string) []DeviceAuthorizationResponse {
	t.Helper()
	w := serveAs(s, authedRequest(t, s, http.MethodGet, APIVersionPrefix+"/security/devices/authorizations", user, ""))
	require.Equal(t, http.StatusOK, w.Code, w.Body)
	var got DeviceAuthorizationsResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
	require.NotNil(t, got.Authorizations, "an empty list is [], not null")
	return got.Authorizations
}
