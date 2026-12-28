package ifapproval_test

import (
	"os"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/testutil/accesstest"
)

func TestMain(m *testing.M) { os.Exit(accesstest.RunAdminOnly(m)) }
