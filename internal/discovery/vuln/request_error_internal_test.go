package vuln

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type brokenProxy struct{}

func (brokenProxy) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New(`invalid proxy address "http://user:SENTINEL@proxy"`)
}

// The client's error quotes a proxy's address with its password.
func TestDownloadErrorsOmitAddresses(t *testing.T) {
	t.Parallel()
	client := &http.Client{Transport: brokenProxy{}}
	nvd, err := NewNVDProvider("")
	require.NoError(t, err)
	nvd.client = client
	_, nvdErr := nvd.SearchByCPE(t.Context(), "cpe:2.3:a:example:example:1:*:*:*:*:*:*:*")
	kev := &KEVProvider{client: client}
	for _, err = range []error{nvdErr, kev.UpdateDatabase(t.Context())} {
		require.ErrorContains(t, err, "could not be read")
		assert.NotContains(t, err.Error(), "SENTINEL")
	}
}

type quotingProxy struct{}

func (quotingProxy) RoundTrip(r *http.Request) (*http.Response, error) {
	return &http.Response{
		StatusCode: http.StatusBadGateway, Request: r,
		Body: io.NopCloser(strings.NewReader("Apikey: " + r.Header.Get("Apikey"))),
	}, nil
}

// A proxy's own page can quote the request, and with it the API key.
func TestNVDStatusErrorOmitsTheAnswer(t *testing.T) {
	t.Parallel()
	nvd, err := NewNVDProvider("SENTINEL")
	require.NoError(t, err)
	nvd.client = &http.Client{Transport: quotingProxy{}}
	_, err = nvd.SearchByCPE(t.Context(), "cpe:2.3:a:example:example:1:*:*:*:*:*:*:*")
	require.ErrorContains(t, err, "status 502")
	assert.NotContains(t, err.Error(), "SENTINEL")
}

func TestNVDKeyCheckErrorsOmitTheKey(t *testing.T) {
	t.Parallel()
	for want, proxy := range map[string]http.RoundTripper{
		"could not be read": brokenProxy{}, "unexpected status 502": quotingProxy{},
	} {
		valid, err := validateNVDAPIKey(t.Context(), &http.Client{Transport: proxy}, "SENTINEL")
		require.ErrorContains(t, err, want)
		assert.NotContains(t, err.Error(), "SENTINEL")
		assert.False(t, valid)
	}
}
