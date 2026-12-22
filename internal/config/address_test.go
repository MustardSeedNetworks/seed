package config_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/config"
)

// awkwardPasswords hold what ends a part of an address, or may not stand in one.
// Each has "sekret" on both sides of it, so that a half left behind shows.
func awkwardPasswords() []string {
	return []string{
		"sekret",
		"sekret sekret",
		"sekret/sekret",
		"sekret?sekret",
		"sekret#sekret",
		"sekret@sekret",
		"sekret%sekret",
		"sekret%zzsekret",
		`sekret"sekret`,
		"sekret'sekret",
		"sekrét-sekret-ß",
		"sekret:sekret",
		"12/sekret",
		`sekret\sekret`,
		"[sekret]",
		"sekret@h/sekret",
		"sekret/@sekret?sekret#sekret",
		"sekret://sekret",
	}
}

func TestCleanAddressLeavesNoPartOfAPassword(t *testing.T) {
	t.Parallel()
	for _, password := range awkwardPasswords() {
		for _, address := range []string{
			"https://user:" + password + "@host.example/x",
			"https://user:" + password + "@host.example",
			"opc.tcp://user:" + password + "@host.example:4840",
			"user:" + password + "@host.example/x",
			" https://user:" + password + "@host.example/x?mail=a@b.example",
		} {
			clean := config.CleanAddress(address)
			require.NotContains(t, clean, "sekr", address)
			require.NotContains(t, clean, "user", address)
			require.Equal(t, clean, config.CleanAddress(clean), "cleaned once is clean: %s", address)
		}
		name := "Portal https://user:" + password + "@host.example/x (main)"
		require.NotContains(t, config.CleanText(name), "sekr", name)
	}
}

func TestCleanAddress(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"https://u:p@h:8443/a?b=c":        "https://h:8443/a?b=c",
		" https://u%40x:p%3A1@h ":         "https://h",
		"https://token@h":                 "https://h",
		"opc.tcp://u:p@h:4840":            "opc.tcp://h:4840",
		"https://u:a@b@h/x":               "https://h/x",
		"https://u:p q@h/x":               "https://h/x",
		"https://u:p/q@h/x":               "https://",
		"https://u:p@h/x?mail=a@b.co":     "https://",
		"https://h:8443/x@y":              "https://",
		"https://h:8443/x?a@b.co":         "https://",
		"https://h:8443/x?mail=a#b@c":     "https://",
		"https://h:8443/x@y?mail=a@b.co":  "https://",
		"https://u:12?3@h":                "https://",
		"u:12?x=3@h":                      "",
		"u:p@h/x":                         "",
		"https://h/path@x?mail=a@b.co":    "https://h/path@x?mail=a@b.co",
		"https://h/@scope/name":           "https://h/@scope/name",
		"https://h:8443/x?mail=a@b.co":    "https://h:8443/x?mail=a@b.co",
		"https://h:1/?t=10:30&to=a@b,c@d": "https://h:1/?t=10:30&to=a@b,c@d",
		"https://[fe80::1]/x?mail=a@b.co": "https://[fe80::1]/x?mail=a@b.co",
		"https://h:8443/x?mail=a%40b.co":  "https://h:8443/x?mail=a%40b.co",
		"h:554":                           "h:554",
		"https://":                        "https://",
		"":                                "",
	} {
		require.Equal(t, want, config.CleanAddress(in), in)
	}
}

func TestCleanText(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"https://u:p@h/x":          "https://h/x",
		"EHR https://u:p@h/x":      "EHR https://h/x",
		"EHR https://u:p@h/x main": "EHR https://",
		"https://h/x main":         "https://h/x main",
		"ops@example.com":          "ops@example.com",
		"a:b@c":                    "a:b@c",
		" plain name":              " plain name",
	} {
		require.Equal(t, want, config.CleanText(in), in)
	}
}

func TestStripProfileCredentialsCleansAwkwardAddresses(t *testing.T) {
	t.Parallel()
	for _, password := range awkwardPasswords() {
		for _, address := range []string{"https://user:" + password + "@h.example/x", "user:" + password + "@h.example"} {
			document, err := json.Marshal(map[string]any{"healthChecks": map[string]any{"http_endpoints": []any{
				map[string]any{"name": address, "url": address, "expected_status": 200},
			}}})
			require.NoError(t, err)
			clean, err := config.StripProfileCredentials(string(document))
			require.NoError(t, err)
			require.NotContains(t, clean, "sekr", address)
			require.Contains(t, clean, `"expected_status":200`)
		}
	}
}

func TestUserIn(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]config.UserPart{
		"https://h:8443/x?mail=a@b.co": config.NoUser,
		"https://u:p@h/x":              config.HasUser,
		"https://u:p q@h/x":            config.HasUser,
		"https://h:8443/x@y":           config.MayHaveUser,
		"u:p@h/x":                      config.MayHaveUser,
	} {
		require.Equal(t, want, config.UserIn(in), in)
	}
}
