package api

import (
	"os"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/update/updatetest"
)

// An in-place update moves a real MSI install to the next version and back. CI
// builds the two packages (windows-service in ci.yml). It is not parallel: it
// installs Seed on the machine.
func TestUpdateReplacesTheInstalledPackage(t *testing.T) {
	older, newer := os.Getenv("SEED_TEST_MSI_OLDER"), os.Getenv("SEED_TEST_MSI_NEWER")
	if older == "" || newer == "" {
		t.Skip("set SEED_TEST_MSI_OLDER (0.0.1) and SEED_TEST_MSI_NEWER (0.0.2)")
	}
	updatetest.MSI{
		Product:      UpdateProduct(),
		ProductName:  "Seed",
		Task:         WindowsUpdateTask,
		Older:        older,
		OlderVersion: "0.0.1",
		Newer:        newer,
		NewerVersion: "0.0.2",
	}.Run(t)
}
