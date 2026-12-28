// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/license"
)

func TestRestoreNamesAMissingLicense(t *testing.T) {
	said := func(dir string) string {
		t.Helper()
		m, err := license.NewManagerWithDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		var out strings.Builder
		nameMissingLicense(&out, m)
		return out.String()
	}

	t.Run("none", func(t *testing.T) {
		if got := said(t.TempDir()); !strings.Contains(got, "has no license") ||
			!strings.Contains(got, "Settings > License") {
			t.Errorf("restore says %q without a license", got)
		}
	})
	t.Run("a trial", func(t *testing.T) {
		dir := t.TempDir()
		m, err := license.NewManagerWithDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		if result := m.StartTrial(); !result.Success {
			t.Fatal(result.Message)
		}
		if got := said(dir); got != "" {
			t.Errorf("restore says %q with a license", got)
		}
	})
	t.Run("unknown", func(t *testing.T) {
		file := filepath.Join(t.TempDir(), "file")
		if err := os.WriteFile(file, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if got := said(file); got != "" {
			t.Errorf("restore says %q without knowing whether there is a license", got)
		}
	})
}
