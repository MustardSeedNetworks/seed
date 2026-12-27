package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/alerts/inbox"
	"github.com/MustardSeedNetworks/seed/internal/config"
	discoverysettings "github.com/MustardSeedNetworks/seed/internal/discovery/settings"
	"github.com/MustardSeedNetworks/seed/internal/polling/targets"
	securitysettings "github.com/MustardSeedNetworks/seed/internal/security/settings"
	"github.com/MustardSeedNetworks/seed/internal/wmi"
)

type errCase struct {
	name       string
	status     int
	code       apierr.Code
	field      string
	wantInBody string
}

func decodeAPIErr(t *testing.T, rec *httptest.ResponseRecorder) apierr.Body {
	t.Helper()
	var body apierr.Body
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body), rec.Body.String())
	return body
}

func requireActionable(t *testing.T, rec *httptest.ResponseRecorder, c errCase) {
	t.Helper()
	body := decodeAPIErr(t, rec)
	require.Equal(t, c.status, rec.Code, rec.Body.String())
	require.Equal(t, c.code, body.Code)
	require.NotEmpty(t, body.Message)
	require.NotEmpty(t, body.Hint, "every failure names a next step")
	require.Equal(t, c.field, body.Field)
	if c.wantInBody != "" {
		require.Contains(t, body.Message+" "+body.Hint, c.wantInBody)
	}
}

func TestWriteSubnetResultFailures(t *testing.T) {
	cases := []struct {
		errCase

		err error
	}{
		{errCase{"invalid cidr", 400, apierr.InvalidInput, "cidr", ""}, discoverysettings.ErrInvalidCIDR},
		{errCase{"exists", 409, apierr.Conflict, "cidr", ""}, discoverysettings.ErrSubnetExists},
		{errCase{"decision", 400, apierr.InvalidInput, "decision", ""}, discoverysettings.ErrInvalidDecision},
		{errCase{"not learned", 409, apierr.Conflict, "", ""}, discoverysettings.ErrNotLearned},
		{errCase{"missing", 404, apierr.NotFound, "", ""}, discoverysettings.ErrSubnetNotFound},
		{errCase{"save", 500, apierr.Internal, "", ""}, errors.New("disk full")},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			(&Server{}).writeSubnetResult(rec, httptest.NewRequest(http.MethodPost, "/x", http.NoBody), c.err, "ok")
			requireActionable(t, rec, c.errCase)
			require.NotContains(t, rec.Body.String(), "disk full")
		})
	}
}

func TestWritePollingErrorFailures(t *testing.T) {
	cases := []struct {
		errCase

		err error
	}{
		{errCase{"store", 503, apierr.Unavailable, "", ""}, targets.ErrUnavailable},
		{errCase{"missing", 404, apierr.NotFound, "", ""}, targets.ErrNotFound},
		{
			errCase{"invalid", 400, apierr.InvalidInput, "", "'name' required"},
			targets.ValidationError{Msg: "'name' required"},
		},
		{errCase{"internal", 500, apierr.Internal, "", ""}, errors.New("sql: broken")},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			writePollingError(
				rec,
				httptest.NewRequest(http.MethodGet, "/x", http.NoBody),
				c.err,
				"Target could not be loaded",
			)
			requireActionable(t, rec, c.errCase)
			require.NotContains(t, rec.Body.String(), "sql: broken")
		})
	}
}

func TestWriteWMIErrorFailures(t *testing.T) {
	cases := []struct {
		errCase

		err error
	}{
		{errCase{"invalid", 400, apierr.InvalidInput, "", "host required"}, wmi.ValidationError{Msg: "host required"}},
		{errCase{"missing", 404, apierr.NotFound, "", ""}, wmi.ErrNotFound},
		{errCase{"store", 503, apierr.Unavailable, "", ""}, wmi.ErrUnavailable},
		{errCase{"internal", 500, apierr.Internal, "", ""}, errors.New("sql: broken")},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			writeWMIError(rec, httptest.NewRequest(http.MethodGet, "/x", http.NoBody), c.err)
			requireActionable(t, rec, c.errCase)
			require.NotContains(t, rec.Body.String(), "sql: broken")
		})
	}
}

func TestWriteAlertErrorFailures(t *testing.T) {
	cases := []struct {
		errCase

		err error
	}{
		{errCase{"store", 503, apierr.Unavailable, "", ""}, inbox.ErrUnavailable},
		{errCase{"internal", 500, apierr.Internal, "", ""}, errors.New("sql: broken")},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			writeAlertError(
				rec,
				httptest.NewRequest(http.MethodGet, "/x", http.NoBody),
				c.err,
				"Alert could not be read",
			)
			requireActionable(t, rec, c.errCase)
			require.NotContains(t, rec.Body.String(), "sql: broken")
		})
	}
}

type rogueStore struct{ cfg config.Config }

func (s *rogueStore) Read(fn func(*config.Config)) { fn(&s.cfg) }
func (s *rogueStore) Write(fn func(*config.Config) error) error {
	return fn(&s.cfg)
}

func TestRogueDHCPStartRefusedWhenDisabled(t *testing.T) {
	s := &Server{securitySettings: securitysettings.NewService(&rogueStore{}, nil)}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/x", http.NoBody)

	s.handleRogueDHCPStart(rec, req, nil, &RogueDHCPResponse{})

	requireActionable(t, rec, errCase{"disabled", 422, apierr.Precondition, "", "Settings > Network & Discovery"})
}
