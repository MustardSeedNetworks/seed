// SPDX-License-Identifier: BUSL-1.1

//go:build !windows

package paths_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/paths"
)

// A user who may not look at a file has only its name to go by.
func TestMayBeSameFileOutOfSight(t *testing.T) {
	t.Parallel()
	if os.Geteuid() == 0 {
		t.Skip("root may look at every file")
	}
	service := filepath.Join(t.TempDir(), "service")
	if err := os.Mkdir(service, 0o700); err != nil {
		t.Fatal(err)
	}
	config, link := filepath.Join(service, "seed.json"), filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(service, link); err != nil {
		t.Fatal(err)
	}
	throughLink := filepath.Join(link, "seed.json")
	if !paths.MayBeSameFile(throughLink, config) {
		t.Error("the file is not known through a link")
	}
	if err := os.Chmod(service, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(service, 0o700) })
	if !paths.MayBeSameFile(service+"/../service/seed.json", config) {
		t.Error("the file is not known by its own name")
	}
	if paths.MayBeSameFile(throughLink, config) {
		t.Error("a file out of sight is known by another name")
	}
}
