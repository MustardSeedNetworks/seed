package api

// secret_entry_internal_test.go pins two rules for every route that takes a
// secret: a stored one is not sent to a new destination, and an encrypted
// value is not accepted as one.

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/app"
	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/meraki"
)

func TestVendorAPIKeyStaysWithItsEndpoint(t *testing.T) {
	t.Parallel()
	s, cfg, _ := newIntegrationsServer(t)
	put := func(body string) *httptest.ResponseRecorder {
		return serveIntegration(t, s.handleMerakiSettings, "meraki", http.MethodPut, body)
	}
	require.Equal(t, http.StatusOK, put(`{"choice":"on","apiKey":"key"}`).Code)
	key := cfg.Integrations.Meraki.APIKey

	require.Equal(t, http.StatusOK, put(`{"choice":"on","endpoint":"`+meraki.DefaultEndpoint+`/"}`).Code,
		"the vendor's own endpoint spelled out")
	require.Equal(t, key, cfg.Integrations.Meraki.APIKey)
	for _, choice := range []string{"on", "off"} {
		w := put(`{"choice":"` + choice + `","endpoint":"https://other.example"}`)
		require.Equal(t, http.StatusBadRequest, w.Code)
		require.Contains(t, w.Body.String(), "enter it again")
	}
	require.Equal(t, http.StatusOK, put(`{"choice":"on","endpoint":"https://other.example","apiKey":"new"}`).Code)
	require.NotEqual(t, key, cfg.Integrations.Meraki.APIKey)

	w := put(`{"choice":"on","endpoint":"https://other.example","apiKey":"` + key + `"}`)
	require.Equal(t, http.StatusBadRequest, w.Code)
	require.Contains(t, w.Body.String(), "already encrypted")
	require.NotContains(t, w.Body.String(), key)
}

func TestEoXClientSecretStaysWithItsAddresses(t *testing.T) {
	t.Parallel()
	cfg := &config.Config{}
	require.NoError(t, cfg.InitCredentialKeyring(t.TempDir()))
	s := &Server{
		config:        cfg,
		lifecycleFeed: app.NewLifecycleFeed(cfg, filepath.Join(t.TempDir(), "config.json")),
	}
	update := func(extra string) int {
		w := httptest.NewRecorder()
		s.handleLifecycleFeed(w, newAuthedRequest(http.MethodPut, "/api/v1/lifecycle/feed",
			[]byte(`{"choice":"off","clientId":"c"`+extra+`}`), "admin"))
		return w.Code
	}
	require.Equal(t, http.StatusOK, update(`,"clientSecret":"s"`))
	require.Equal(t, http.StatusOK, update(``))
	require.Equal(t, http.StatusBadRequest, update(`,"tokenUrl":"https://other.example/t"`))
	require.Equal(t, http.StatusBadRequest, update(`,"endpoint":"https://other.example"`))
	require.Equal(t, http.StatusBadRequest, update(`,"clientSecret":"`+cfg.Lifecycle.EoXFeed.ClientSecret+`"`))
	require.Equal(t, http.StatusOK, update(`,"tokenUrl":"https://other.example/t","clientSecret":"new"`))
}
