package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/license"
)

func TestOnlyProUsesInterfacesBesidesTheSelectedOne(t *testing.T) {
	const wired, wireless = `{"interface":{"ethernet":["eth0","eth1"]}}`, `{"interface":{"wifi_list":["wlan1"]}}`
	tests := map[string]struct {
		config string
		free   bool
	}{
		"nothing listed":               {`{}`, true},
		"the selected one":             {`{"interface":{"ethernet":["eth0",""]}}`, true},
		"the chosen one while missing": {`{"interface":{"ethernet":["eth9"]}}`, true},
		"the one for Wi-Fi":            {`{"interface":{"wifi":"wlan0","wifi_list":["wlan0"]}}`, true},
		"another wired one":            {wired, false},
		"a single other one":           {`{"interface":{"ethernet":["eth1"]}}`, false},
		"another wireless one":         {wireless, false},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			for tier, want := range map[license.Tier]bool{
				license.TierFree: tt.free, license.TierStarter: tt.free, license.TierPro: true,
			} {
				s := choiceServer(t, newSettings(t), nil, "eth0")
				s.config.Interface.Chosen.Name = "eth9"
				s.licenseMgr = licenseManagerAt(t, tier)
				w := httptest.NewRecorder()
				r := httptest.NewRequest(http.MethodPost, "/api/v1/profiles", http.NoBody)
				require.Equal(t, want, s.enforceMultiInterfaceGate(w, r, []byte(tt.config)), "%v", tier)
				if !want {
					require.Equal(t, http.StatusUnprocessableEntity, w.Code)
				}
			}
		})
	}
}
