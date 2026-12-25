package config_test

import (
	"errors"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/config"
)

// fillNamed sets every text below value to the path of its field, and returns the
// paths.
func fillNamed(value reflect.Value, path string) []string {
	if value.Kind() == reflect.String {
		value.SetString(path)
		return []string{path}
	}
	if value.Kind() == reflect.Slice {
		value.Set(reflect.MakeSlice(value.Type(), 1, 1))
		return fillNamed(value.Index(0), path)
	}
	if value.Kind() == reflect.Pointer {
		value.Set(reflect.New(value.Type().Elem()))
		return fillNamed(value.Elem(), path)
	}
	if value.Kind() != reflect.Struct {
		return nil
	}
	var paths []string
	for i := range value.NumField() {
		field := value.Type().Field(i)
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		if field.IsExported() && name != "-" {
			paths = append(paths, fillNamed(value.Field(i), path+"."+name)...)
		}
	}
	return paths
}

// TestStoredCredentialsMissesNone fails for a setting that is named like a
// credential and is not in StoredCredentials.
func TestStoredCredentialsMissesNone(t *testing.T) {
	cfg := &config.Config{}
	paths := fillNamed(reflect.ValueOf(cfg).Elem(), "")
	named := regexp.MustCompile(`(?i)(pass|secret|token|community|api_?key|private|credential|hash|psk|username)`)
	stored := cfg.StoredCredentials()
	found := 0
	for _, path := range paths {
		if !named.MatchString(path) {
			continue
		}
		// The names of accounts, and an address.
		if slices.Contains([]string{
			".auth.default_username", ".alerts.email.username", ".lifecycle.eox_feed.token_url",
		}, path) {
			continue
		}
		found++
		require.True(t, slices.ContainsFunc(stored, func(s config.StoredCredential) bool { return s.Value == path }),
			"add %s to StoredCredentials", path)
	}
	require.Equal(t, len(stored), found, "stored: %v", stored)
}

func TestCredentialChanges(t *testing.T) {
	t.Parallel()
	open := func(sealed string) (string, error) {
		text, _, ok := strings.Cut(sealed, "|")
		if !ok {
			return "", errors.New("not sealed")
		}
		return text, nil
	}
	secret := func(of, value string) config.StoredCredential {
		return config.StoredCredential{Field: "checkToken", Of: of, Value: value}
	}
	change := func(of, change string) config.CredentialChange {
		return config.CredentialChange{Field: "checkToken", Of: of, Change: change}
	}
	type stored = []config.StoredCredential
	for name, tc := range map[string]struct {
		before, after stored
		want          []config.CredentialChange
	}{
		"kept":           {stored{secret("a", "x|1")}, stored{secret("a", "x|1")}, nil},
		"sealed again":   {stored{secret("a", "x|1")}, stored{secret("a", "x|2")}, nil},
		"renamed":        {stored{secret("a", "x|1")}, stored{secret("b", "x|1")}, nil},
		"replaced":       {stored{secret("a", "x|1")}, stored{secret("a", "y|1")}, []config.CredentialChange{change("a", "changed")}},
		"unreadable":     {stored{secret("a", "x")}, stored{secret("a", "x|1")}, []config.CredentialChange{change("a", "changed")}},
		"added":          {nil, stored{secret("a", "x|1")}, []config.CredentialChange{change("a", "added")}},
		"removed":        {stored{secret("a", "x|1")}, nil, []config.CredentialChange{change("a", "removed")}},
		"another's text": {stored{secret("a", "x|1")}, stored{secret("b", "x|2")}, []config.CredentialChange{change("a", "removed"), change("b", "added")}},
		"two of one name": {
			stored{secret("a", "x|1"), secret("a", "y|1")},
			stored{secret("a", "z|1"), secret("a", "x|1")},
			[]config.CredentialChange{change("a", "changed")},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			before, after := slices.Clone(tc.before), slices.Clone(tc.after)
			require.Equal(t, tc.want, config.CredentialChanges(tc.before, tc.after, open))
			require.Equal(t, before, tc.before)
			require.Equal(t, after, tc.after)
		})
	}
}
