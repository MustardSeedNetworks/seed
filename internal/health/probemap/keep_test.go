package probemap_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/health/probemap"
	"github.com/MustardSeedNetworks/seed/internal/probe"
)

func storedProbes(t *testing.T, hc config.HealthChecksConfig) []probe.Probe {
	t.Helper()
	probes, err := probemap.ProbesFromConfig(&hc)
	require.NoError(t, err)
	for i := range probes {
		probes[i].ID = string(rune('a' + i))
	}
	return probes
}

func TestKeepStoredFollowsAnEditedCheck(t *testing.T) {
	tcp := func(name, host string, port int) config.TCPPortTest {
		return config.TCPPortTest{Name: name, Host: host, Port: port, Enabled: true}
	}
	stored := []config.TCPPortTest{tcp("web", "h1", 80), tcp("tls", "h1", 443), tcp("ssh", "h2", 22)}
	tests := []struct {
		name  string
		saved []config.TCPPortTest
		want  []string
	}{
		{"unchanged", stored, []string{"a", "b", "c"}},
		{"another order", []config.TCPPortTest{stored[2], stored[1], stored[0]}, []string{"c", "b", "a"}},
		{"one removed", stored[1:], []string{"b", "c"}},
		{"renamed", []config.TCPPortTest{tcp("site", "h1", 80), stored[1], stored[2]}, []string{"a", "b", "c"}},
		{"another port", []config.TCPPortTest{stored[0], tcp("tls", "h1", 8443), stored[2]}, []string{"a", "b", "c"}},
		{"another host", []config.TCPPortTest{stored[0], stored[1], tcp("ssh", "h3", 22)}, []string{"a", "b", ""}},
		{
			"added on the same host",
			append([]config.TCPPortTest{tcp("new", "h1", 81)}, stored...),
			[]string{"", "a", "b", "c"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			saved, err := probemap.ProbesFromConfig(&config.HealthChecksConfig{TCPPorts: tt.saved})
			require.NoError(t, err)
			require.NoError(t, probemap.KeepStored(storedProbes(t, config.HealthChecksConfig{TCPPorts: stored}), saved))
			got := make([]string, 0, len(saved))
			for _, p := range saved {
				got = append(got, p.ID)
			}
			require.Equal(t, tt.want, got)
		})
	}
}

func TestKeepStoredSendsNoCredentialToAnotherHost(t *testing.T) {
	stored := storedProbes(t, config.HealthChecksConfig{SQLEndpoints: []config.SQLEndpoint{
		{Name: "db", Driver: "mysql", Host: "h1", Username: "reader", Password: "example", Enabled: true},
	}})
	stored[0].IntervalSeconds = 300
	stored[0].Warning = []byte(`{"latency_ms":5}`)
	for host, keeps := range map[string]bool{"h1": true, "h2": false} {
		saved, err := probemap.ProbesFromConfig(&config.HealthChecksConfig{SQLEndpoints: []config.SQLEndpoint{
			{Name: "db", Driver: "postgres", Host: host, Enabled: false},
		}})
		require.NoError(t, err)
		require.NoError(t, probemap.KeepStored(stored, saved))
		hc, err := probemap.EndpointsFromProbes(saved)
		require.NoError(t, err)
		want := config.SQLEndpoint{Name: "db", Driver: "postgres", Host: host}
		if keeps {
			want.Username, want.Password = "reader", "example"
			require.Equal(t, 300, saved[0].IntervalSeconds)
			require.JSONEq(t, `{"latency_ms":5}`, string(saved[0].Warning))
		}
		require.Equal(t, want, hc.SQLEndpoints[0])
	}
}
