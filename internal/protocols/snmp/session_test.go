package snmp_test

import (
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/protocols/snmp"
)

func TestSessionPinned(t *testing.T) {
	t.Parallel()
	session := &snmp.Session{
		Communities:   []snmp.Community{{ID: "c1", String: "one"}, {ID: "c2", String: "two"}},
		V3Credentials: []snmp.V3Credential{{ID: "v1", Username: "ops"}, {ID: "v2", Username: "noc"}},
	}
	tests := []struct {
		name      string
		ref       snmp.CredentialRef
		community string
		v3User    string
	}{
		{name: "community", ref: snmp.CredentialRef{ID: "c2", Version: snmp.VersionV2c}, community: "two"},
		{name: "v3 identity", ref: snmp.CredentialRef{ID: "v1", Version: snmp.VersionV3}, v3User: "ops"},
		{name: "removed credential", ref: snmp.CredentialRef{ID: "c9", Version: snmp.VersionV2c}},
		{name: "id under the other version", ref: snmp.CredentialRef{ID: "c1", Version: snmp.VersionV3}},
		{name: "no identity", ref: snmp.CredentialRef{Version: snmp.VersionV2c}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			pinned, ok := session.Pinned(tt.ref)
			if want := tt.community != "" || tt.v3User != ""; ok != want {
				t.Fatalf("Pinned() ok = %v, want %v", ok, want)
			}
			if !ok {
				return
			}
			total := len(pinned.Communities) + len(pinned.V3Credentials)
			if total != 1 {
				t.Fatalf("pinned session holds %d credentials, want 1", total)
			}
			if tt.community != "" && pinned.Communities[0].String != tt.community {
				t.Errorf("community = %q, want %q", pinned.Communities[0].String, tt.community)
			}
			if tt.v3User != "" && pinned.V3Credentials[0].Username != tt.v3User {
				t.Errorf("v3 user = %q, want %q", pinned.V3Credentials[0].Username, tt.v3User)
			}
		})
	}
}
