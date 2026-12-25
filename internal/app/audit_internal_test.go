package app

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/config"
)

func TestWithCredentialChanges(t *testing.T) {
	t.Parallel()
	changes := []config.CredentialChange{{Field: "sshPassword", Change: config.CredentialChanged}}
	const list = `"credentialChanges":[{"field":"sshPassword","change":"changed"}]`
	for after, want := range map[string]string{
		"":              `{` + list + `}`,
		"null":          `{` + list + `}`,
		"{}":            `{` + list + `}`,
		`{"name":"a}"}`: `{"name":"a}",` + list + `}`,
	} {
		got, err := withCredentialChanges(after, changes)
		require.NoError(t, err, after)
		require.JSONEq(t, want, got)
	}
	got, err := withCredentialChanges(`["a"]`, changes)
	require.Error(t, err)
	require.Equal(t, `["a"]`, got)

	got, err = withCredentialChanges(`["a"]`, nil)
	require.NoError(t, err)
	require.Equal(t, `["a"]`, got)
}
