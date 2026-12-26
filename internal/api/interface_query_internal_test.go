package api

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/require"
)

// Windows names hold spaces and signs, such as "vEthernet (nat)". A read that
// names an interface of this host has to reach that one, not fall back.
func TestAReadReachesTheInterfaceItNames(t *testing.T) {
	t.Parallel()
	names, err := hostInterfaceNames()
	require.NoError(t, err)
	require.NotEmpty(t, names)
	for _, name := range names {
		r := httptest.NewRequest(http.MethodGet, "/?interface="+url.QueryEscape(name), http.NoBody)
		require.Equal(t, name, (&Server{}).getInterfaceFromRequest(r))

		w := httptest.NewRecorder()
		radio, ok := (&Server{}).wifiScanInterface(w, r)
		require.True(t, ok, "%s: %s", name, w.Body.String())
		require.Equal(t, name, radio)
	}
}
