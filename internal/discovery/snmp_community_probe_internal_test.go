package discovery

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/protocols/snmp"
)

// The community probe runs only for a device that answered over SNMPv3, and
// only when the operator configured a community; what it records never names
// the community.
func TestCheckCommunityExposure(t *testing.T) {
	t.Parallel()
	const secret = "s3cret-community"
	withCommunity := &snmp.Session{
		Communities:   []snmp.Community{{ID: "row-1", String: secret}},
		V3Credentials: []snmp.V3Credential{{ID: "row-2", Name: "ops", Username: "ops"}},
	}
	v3Only := &snmp.Session{V3Credentials: withCommunity.V3Credentials}
	tests := []struct {
		name       string
		session    *snmp.Session
		answeredBy string
		agentSays  bool
		wantProbe  bool
		wantFlag   bool
	}{
		{
			name: "a v3 device answering a configured community is flagged", session: withCommunity,
			answeredBy: snmp.VersionV3, agentSays: true, wantProbe: true, wantFlag: true,
		},
		{
			name: "a v3 device refusing every community is not flagged", session: withCommunity,
			answeredBy: snmp.VersionV3, wantProbe: true,
		},
		{name: "no community configured sends nothing", session: v3Only, answeredBy: snmp.VersionV3, agentSays: true},
		{name: "a v2c-only device is not probed", session: withCommunity, answeredBy: snmp.VersionV2c, agentSays: true},
		{name: "a device that answered nothing is not probed", session: withCommunity, agentSays: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			probed := false
			c := &SNMPCollector{
				session: tt.session,
				communityProbe: func(_ context.Context, ip string, cfg *snmp.Session) bool {
					probed = true
					require.Equal(t, "10.0.0.1", ip)
					require.Same(t, tt.session, cfg)
					return tt.agentSays
				},
			}
			data := &SNMPFullData{Credential: snmp.CredentialRef{ID: "row-2", Version: tt.answeredBy}}

			c.checkCommunityExposure(t.Context(), "10.0.0.1", data)

			require.Equal(t, tt.wantProbe, probed)
			require.Equal(t, tt.wantFlag, data.AnswersCommunity)
			out, err := json.Marshal(data)
			require.NoError(t, err)
			require.NotContains(t, string(out), secret)
			require.NotContains(t, string(out), "row-1")
		})
	}
}
