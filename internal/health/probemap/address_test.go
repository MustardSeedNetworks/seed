package probemap_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/health/probemap"
	"github.com/MustardSeedNetworks/seed/internal/probe"
)

func TestCleanAddress(t *testing.T) {
	const dirty, clean = "https://u:p@h/x", "https://h/x"
	for kind, param := range map[string]string{
		probe.KindHTTP: "url", probe.KindFHIR: "base_url", probe.KindLTI: "launch_url",
		probe.KindRTSP: "url", probe.KindOPCUA: "endpoint_url",
	} {
		for params, want := range map[string]string{
			`{"` + param + `":"` + dirty + `","k":1}`: `{"name":"` + clean + `","` + param + `":"` + clean + `","k":1}`,
			`{"` + param + `":"` + dirty:              `{"name":"` + clean + `","` + param + `":"` + clean + `"}`,
		} {
			p := probe.Probe{Kind: kind, Target: dirty, DisplayName: dirty, Params: []byte(params)}
			cleaned, err := probemap.CleanAddress(&p)
			require.NoError(t, err)
			require.True(t, cleaned, kind)
			require.Equal(t, clean, p.Target)
			require.Equal(t, clean, p.DisplayName)
			require.JSONEq(t, want, string(p.Params))

			cleaned, err = probemap.CleanAddress(&p)
			require.NoError(t, err)
			require.False(t, cleaned, kind)
		}
	}
}

// A row that cannot be read hides neither the others nor their credentials.
func TestAnUnreadableProbeIsLeftOut(t *testing.T) {
	stored := []probe.Probe{
		{ID: "broken", Kind: probe.KindTCP, Target: "h", Params: []byte(`{"port":`)},
		{ID: "wrong", Kind: probe.KindTCP, Target: "h", Params: []byte(`{"port":"x"}`)},
		{
			ID: "good", Kind: probe.KindFHIR, DisplayName: "ehr", Target: "https://h",
			Params: []byte(`{"auth_type":"bearer","bearer_token":"t"}`),
		},
	}
	var skipped []string
	hc := probemap.EndpointsFromProbes(stored, func(p probe.Probe, err error) {
		require.Error(t, err)
		skipped = append(skipped, p.ID)
	})
	require.Equal(t, []string{"broken", "wrong"}, skipped)
	require.Len(t, hc.FHIREndpoints, 1)
	require.Empty(t, hc.TCPPorts)

	saved, err := probemap.ProbesFromConfig(&config.HealthChecksConfig{
		TCPPorts:      []config.TCPPortTest{{Name: "new", Host: "h", Port: 22}},
		FHIREndpoints: []config.FHIREndpoint{{Name: "ehr", BaseURL: "https://h", AuthType: "bearer"}},
	})
	require.NoError(t, err)
	require.NoError(t, probemap.KeepStored(stored, saved))
	require.Equal(t, "good", saved[1].ID)
	var params map[string]any
	require.NoError(t, json.Unmarshal(saved[1].Params, &params))
	require.Equal(t, "t", params["bearer_token"])
}
