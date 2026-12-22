package probemap_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/health/probemap"
	"github.com/MustardSeedNetworks/seed/internal/probe"
)

func TestCleanAddress(t *testing.T) {
	const dirty, clean = "https://u:p@h/x", "https://h/x"
	for kind, param := range map[string]string{
		probe.KindHTTP: "url", probe.KindFHIR: "base_url", probe.KindLTI: "launch_url",
		probe.KindRTSP: "url", probe.KindOPCUA: "endpoint_url",
	} {
		p := probe.Probe{Kind: kind, Target: dirty, DisplayName: dirty, Params: []byte(`{"` + param + `":"` + dirty + `","k":1}`)}
		cleaned, err := probemap.CleanAddress(&p)
		require.NoError(t, err)
		require.True(t, cleaned, kind)
		require.Equal(t, clean, p.Target)
		require.Equal(t, clean, p.DisplayName)
		require.JSONEq(t, `{"name":"`+clean+`","`+param+`":"`+clean+`","k":1}`, string(p.Params))

		cleaned, err = probemap.CleanAddress(&p)
		require.NoError(t, err)
		require.False(t, cleaned, kind)
	}
}
