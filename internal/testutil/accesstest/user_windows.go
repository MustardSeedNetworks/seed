package accesstest

import (
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/securedir/securedirtest"
)

func asUser(t *testing.T, run func()) {
	t.Helper()
	t.Setenv(asUserEnv, "1")
	securedirtest.WithoutAdministratorsRights(t, func() string { return "" }, func(string) { run() })
}
