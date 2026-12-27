package accesstest

import (
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/securedir/securedirtest"

	"github.com/MustardSeedNetworks/seed/internal/testutil/tmpdir"
)

func asUser(t *testing.T, run func()) {
	t.Helper()
	t.Setenv(tmpdir.AsUserEnv, "1")
	securedirtest.WithoutAdministratorsRights(t, func() string { return "" }, func(string) { run() })
}
