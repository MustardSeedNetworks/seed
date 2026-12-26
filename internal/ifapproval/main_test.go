package ifapproval_test

import (
	"os"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/testutil/tmpdir"
)

func TestMain(m *testing.M) { os.Exit(tmpdir.RunAdminOnly(m)) }
