package config_test

import (
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/config"
)

func TestMergeProfileJSON(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name, stored, exported, want string
	}{
		{
			"keeps what the daemon's config does not hold",
			`{"settings":{"cardSettings":{"dns":{"enabled":false}}},"interfaces":["eth0"],"dns":{"a":1}}`,
			`{"dns":{"a":2}}`,
			`{"dns":{"a":2},"interfaces":["eth0"],"settings":{"cardSettings":{"dns":{"enabled":false}}}}`,
		},
		{"starts from nothing", ``, `{"dns":{}}`, `{"dns":{}}`},
		{"starts from null", `null`, `{"dns":{}}`, `{"dns":{}}`},
		{"replaces what cannot be read", `{"dns"`, `{"dns":{}}`, `{"dns":{}}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := config.MergeProfileJSON(tt.stored, tt.exported)
			if err != nil {
				t.Fatalf("MergeProfileJSON: %v", err)
			}
			if got != tt.want {
				t.Errorf("got  %s\nwant %s", got, tt.want)
			}
		})
	}
}

// A profile made in the web UI holds only its notes until settings are saved
// with it active. Switching to it used to blank every setting.
func TestApplyProfileJSONKeepsSectionsTheProfileLacks(t *testing.T) {
	t.Parallel()

	cfg := config.DefaultConfig()
	cfg.DisplayOptions.UnitSystem = "metric"
	before, err := cfg.ToProfileJSON()
	if err != nil {
		t.Fatalf("ToProfileJSON: %v", err)
	}
	for _, profile := range []string{`{"notes":"new site"}`, `null`, `{"thresholds":null}`} {
		if err = cfg.ApplyProfileJSON(profile); err != nil {
			t.Fatalf("ApplyProfileJSON(%s): %v", profile, err)
		}
		after, exportErr := cfg.ToProfileJSON()
		if exportErr != nil {
			t.Fatalf("ToProfileJSON: %v", exportErr)
		}
		if after != before {
			t.Fatalf("after applying %s:\n got %s\nwant %s", profile, after, before)
		}
	}

	if err = cfg.ApplyProfileJSON(`{"displayOptions":{"unit_system":"sae"}}`); err != nil {
		t.Fatalf("ApplyProfileJSON: %v", err)
	}
	if cfg.DisplayOptions.UnitSystem != "sae" {
		t.Errorf("a section the profile holds was not applied: %q", cfg.DisplayOptions.UnitSystem)
	}
}
