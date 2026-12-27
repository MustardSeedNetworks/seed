package main

import (
	"os"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/testutil/accesstest"
)

// commandEnv makes the test binary run its arguments as the seed command, in a
// process of its own, since a command gives root up for good.
const commandEnv = "SEED_TEST_RUN_COMMAND"

func TestMain(m *testing.M) {
	if os.Getenv(commandEnv) != "" {
		os.Exit(runCLI(os.Args[1:], os.Stdout, os.Stderr))
	}
	os.Exit(accesstest.RunAdminOnly(m))
}
