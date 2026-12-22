package config_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/config"
)

func TestCleanAddress(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"https://u:p@h:8443/a?b=c":     "https://h:8443/a?b=c",
		" https://u%40x:p%3A1@h ":      "https://h",
		"https://token@h":              "https://h",
		"opc.tcp://u:p@h:4840":         "opc.tcp://h:4840",
		"https://u:a@b@h/x":            "https://h/x",
		"https://u:p%zz@h/x":           "https://h/x",
		"https://h/path@x?mail=a@b.co": "https://h/path@x?mail=a@b.co",
		"ops@example.com":              "ops@example.com",
		" plain name":                  " plain name",
		"":                             "",
	} {
		require.Equal(t, want, config.CleanAddress(in), in)
	}
}
