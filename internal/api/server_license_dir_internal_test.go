package api

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/app"
	"github.com/MustardSeedNetworks/seed/internal/config"
)

// A test server must keep license state out of the user's home directory: a
// host with Pro activated would otherwise run every test as Pro, and a test
// that starts a trial would leave one behind for the developer.
func TestMustNewServerKeepsLicenseStateOutOfHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	s := MustNewServer(t, Deps{
		Config:      config.DefaultConfig(),
		ConfigPath:  filepath.Join(t.TempDir(), "seed.json"),
		Persistence: app.NewPersistence(newTestDB(t)),
	})
	t.Cleanup(s.Close)
	if s.licenseMgr == nil {
		t.Fatal("license manager not built")
	}
	if res := s.licenseMgr.StartTrial(); !res.Success {
		t.Fatalf("StartTrial: %s", res.Message)
	}

	var leaked []string
	walkErr := filepath.WalkDir(home, func(path string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			leaked = append(leaked, path)
		}
		return err
	})
	if walkErr != nil {
		t.Fatalf("walk home: %v", walkErr)
	}
	if len(leaked) > 0 {
		t.Errorf("trial wrote into the user's home: %v", leaked)
	}
}
