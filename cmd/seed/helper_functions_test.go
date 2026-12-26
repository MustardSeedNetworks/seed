package main

import (
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/paths"
)

func TestDistroParsingEdgeCases(t *testing.T) {
	tests := []struct {
		name       string
		content    string
		wantID     string
		wantFamily string
	}{
		{
			name:       "empty content",
			content:    "",
			wantID:     "",
			wantFamily: "",
		},
		{
			name:       "only whitespace",
			content:    "   \n\t\n  ",
			wantID:     "",
			wantFamily: "",
		},
		{
			name:       "no ID_LIKE uses ID for family",
			content:    "ID=customdistro\nNAME=\"Custom Distro\"",
			wantID:     "customdistro",
			wantFamily: "customdistro",
		},
		{
			name:       "has ID_LIKE",
			content:    "ID=mint\nID_LIKE=ubuntu\nNAME=\"Linux Mint\"",
			wantID:     "mint",
			wantFamily: "ubuntu",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			distro := parseOSRelease(tc.content)

			if distro.ID != tc.wantID {
				t.Errorf("ID: got %q, want %q", distro.ID, tc.wantID)
			}
			if distro.Family != tc.wantFamily {
				t.Errorf("Family: got %q, want %q", distro.Family, tc.wantFamily)
			}
		})
	}
}

func TestModeStringAllValues(t *testing.T) {
	// paths.Mode constant values:
	// ModeAuto = 0, ModeUser = 1, ModeSystem = 2
	tests := []struct {
		name     string
		input    paths.Mode
		expected string
	}{
		{"auto", paths.ModeAuto, "auto"},
		{"user", paths.ModeUser, "user"},
		{"system", paths.ModeSystem, "system"},
		{"unknown", paths.Mode(999), "unknown"},
		{"negative", paths.Mode(-1), "unknown"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			result := modeString(tc.input)

			if result != tc.expected {
				t.Errorf("modeString(%d): got %q, want %q", tc.input, result, tc.expected)
			}
		})
	}
}
