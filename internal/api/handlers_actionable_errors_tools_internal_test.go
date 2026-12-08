package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/foundation/pkg/apierr"
	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/topology"
)

type toolsErrCase struct {
	name       string
	status     int
	code       apierr.Code
	field      string
	wantInBody string
}

func decodeToolsErr(t *testing.T, rec *httptest.ResponseRecorder) apierr.Body {
	t.Helper()
	var body apierr.Body
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body), rec.Body.String())
	return body
}

func requireToolsErr(t *testing.T, rec *httptest.ResponseRecorder, c toolsErrCase) {
	t.Helper()
	body := decodeToolsErr(t, rec)
	require.Equal(t, c.status, rec.Code, rec.Body.String())
	require.Equal(t, c.code, body.Code)
	require.NotEmpty(t, body.Message)
	require.NotEmpty(t, body.Hint, "every failure names a next step")
	require.Equal(t, c.field, body.Field)
	if c.wantInBody != "" {
		require.Contains(t, body.Message+" "+body.Hint, c.wantInBody)
	}
}

func TestToolHandlerFailuresAreActionable(t *testing.T) {
	t.Parallel()
	s := &Server{}
	cases := []struct {
		toolsErrCase

		name    string
		method  string
		handler http.HandlerFunc
		body    string
	}{
		{
			toolsErrCase{"", 400, apierr.InvalidInput, "target", ""},
			"tcp probe bad target", http.MethodPost, s.handleTCPProbe, `{"target":"bad host!","port":80}`,
		},
		{
			toolsErrCase{"", 400, apierr.InvalidInput, "ports", ""},
			"tcp probe no ports", http.MethodPost, s.handleTCPProbe, `{"target":"192.0.2.10"}`,
		},
		{
			toolsErrCase{"", 400, apierr.InvalidInput, "target", ""},
			"traceroute no target", http.MethodPost, s.handleTraceroute, `{"target":""}`,
		},
		{
			toolsErrCase{"", 400, apierr.InvalidInput, "", ""},
			"traceroute bad protocol", http.MethodPost, s.handleTraceroute, `{"target":"192.0.2.10","protocol":"gre"}`,
		},
		{
			toolsErrCase{"", 400, apierr.InvalidInput, "target", ""},
			"port scan bad target", http.MethodPost, s.handlePortScan, `{"target":"bad host!"}`,
		},
		{
			toolsErrCase{"", 400, apierr.InvalidInput, "ip", ""},
			"fingerprint no ip", http.MethodPost, s.handleAdvancedFingerprint, `{"ip":""}`,
		},
		{
			toolsErrCase{"", 400, apierr.InvalidInput, "", ""},
			"iperf client no server", http.MethodPost, s.handleIperfClient, `{"server":""}`,
		},
		{
			toolsErrCase{"", 400, apierr.InvalidInput, "action", "start"},
			"iperf server bad action", http.MethodPost, s.handleIperfServer, `{"action":"pause"}`,
		},
		{
			toolsErrCase{"", 503, apierr.Unavailable, "", ""},
			"iperf suggestions without discovery", http.MethodGet, s.handleIperfSuggestions, "",
		},
		{
			toolsErrCase{"", 400, apierr.InvalidInput, "", "channel"},
			"alert test bad body", http.MethodPost, s.handleAlertTestSend, `not json`,
		},
		{
			toolsErrCase{"", 400, apierr.InvalidInput, "channel", ""},
			"alert test bad channel", http.MethodPost, s.handleAlertTestSend, `{"channel":"pager"}`,
		},
		{
			toolsErrCase{"", 503, apierr.Unavailable, "", "restart the service"},
			"alert test delivery not running", http.MethodPost, s.handleAlertTestSend, `{"channel":"email"}`,
		},
		{
			toolsErrCase{"", 503, apierr.Unavailable, "", "logging.file"},
			"logs without a log file", http.MethodGet, s.handleLogs, "",
		},
		{
			toolsErrCase{"", 503, apierr.Unavailable, "", ""},
			"link without a network manager", http.MethodGet, s.handleLink, "",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			rec := httptest.NewRecorder()
			tc.handler(rec, httptest.NewRequest(tc.method, "/x", strings.NewReader(tc.body)))
			requireToolsErr(t, rec, tc.toolsErrCase)
		})
	}
}

func TestWriteTopologyErrorBranches(t *testing.T) {
	t.Parallel()
	cases := []struct {
		toolsErrCase

		err error
	}{
		{toolsErrCase{"unwired", 503, apierr.Unavailable, "", "database"}, topology.ErrUnavailable},
		{toolsErrCase{"missing", 404, apierr.NotFound, "", ""}, topology.ErrNodeNotFound},
		{toolsErrCase{"other", 500, apierr.Internal, "", "could not be read"}, http.ErrAbortHandler},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			rec := httptest.NewRecorder()
			writeTopologyError(rec, httptest.NewRequest(http.MethodGet, "/x", http.NoBody), tc.err,
				"The topology links could not be read from the database.")
			requireToolsErr(t, rec, tc.toolsErrCase)
			require.NotContains(t, rec.Body.String(), tc.err.Error()+"\"")
		})
	}
}
