package checkers_test

import (
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/probe"
	"github.com/MustardSeedNetworks/seed/internal/probe/checkers"
)

// An error is kept and shown to everyone, so it never quotes the address.
func TestAnUnusableAddressIsNotQuoted(t *testing.T) {
	t.Parallel()
	for _, checker := range []probe.Checker{
		checkers.NewHTTPChecker(inTheClear), checkers.NewHTTPSChecker(inTheClear), checkers.NewFHIRChecker(inTheClear),
		checkers.NewLTIChecker(inTheClear), checkers.NewRTSPChecker(), checkers.NewOPCUAChecker(),
	} {
		scheme := map[string]string{probe.KindRTSP: "rtsp://", probe.KindOPCUA: "opc.tcp://"}[checker.Kind()]
		if scheme == "" {
			scheme = "https://"
		}
		for _, target := range []string{
			scheme + "user:sek ret@h/x", scheme + "user:sekret/x@h", scheme + "user:sekret%zz@h", scheme + "user:sekret?x@h", scheme,
		} {
			result := checker.Run(t.Context(), probe.Probe{Kind: checker.Kind(), Target: target})
			require.False(t, result.Success)
			require.Equal(t, "the address is not valid", result.Error, "%s %s", checker.Kind(), target)
			require.NotContains(t, string(result.Metadata), "sek")
		}
	}
}

// Nor does it quote what the server sent: the page, a redirect or its headers.
func TestErrorsDoNotQuoteTheAnswer(t *testing.T) {
	t.Parallel()
	raw := func(answer string) string {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		require.NoError(t, err)
		t.Cleanup(func() { _ = listener.Close() })
		go func() {
			for {
				conn, acceptErr := listener.Accept()
				if acceptErr != nil {
					return
				}
				_ = conn.SetDeadline(time.Now().Add(time.Second))
				_, _ = conn.Read(make([]byte, 4096))
				_, _ = conn.Write([]byte(answer))
				_ = conn.Close()
			}
		}()
		return listener.Addr().String()
	}
	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"patient":"sekret","resourceType":12345}`))
	}))
	defer page.Close()
	closed := raw("")
	answers := map[string]string{
		"page":              page.URL,
		"no HTTP":           "http://" + raw("sekret sekret\r\n\r\n"),
		"header":            "http://" + raw("HTTP/1.1 200 OK\r\nsekret sekret\r\n\r\n"),
		"redirect address":  "http://" + raw("HTTP/1.1 302 Found\r\nLocation: http://h:sekret/\r\n\r\n"),
		"redirect to token": "http://" + raw("HTTP/1.1 302 Found\r\nLocation: http://"+closed+"/?token=sekret\r\n\r\n"),
		"cut short":         "http://" + raw("HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\nsekret\r\n"),
	}
	for name, target := range answers {
		for _, checker := range []probe.Checker{
			checkers.NewHTTPChecker(inTheClear), checkers.NewFHIRChecker(inTheClear), checkers.NewLTIChecker(inTheClear),
		} {
			result := checker.Run(t.Context(), probe.Probe{
				Kind: checker.Kind(), Target: target, Params: []byte(`{"body_match":"absent","follow_redirects":true}`),
			})
			require.NotContains(t, result.Error+string(result.Metadata), "sekret", "%s: %s", checker.Kind(), name)
			require.NotContains(t, result.Error, "12345", "%s: %s", checker.Kind(), name)
		}
	}
	host, port, err := net.SplitHostPort(raw("RTSP/1.0 sekret sekret\r\n\r\n"))
	require.NoError(t, err)
	result := checkers.NewRTSPChecker().Run(t.Context(), probe.Probe{Kind: probe.KindRTSP, Target: host + ":" + port})
	require.Equal(t, "the server did not answer in RTSP", result.Error)
	require.NotContains(t, string(result.Metadata), "sekret")
}
