// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// A redacted export may replace an earlier one. An export with its secrets
// never does: the file already there could be open to others.
func TestWriteExport(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := writeExport(path, []byte("secret"), true); err != nil {
		t.Fatalf("first export: %v", err)
	}
	if err := writeExport(path, []byte("other"), true); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("second export with secrets = %v, want ErrExist", err)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "secret" {
		t.Fatalf("export = %q, %v; want the first one kept", got, err)
	}
	if err := writeExport(path, []byte("redacted"), false); err != nil {
		t.Fatalf("redacted export: %v", err)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "redacted" {
		t.Fatalf("export = %q, %v", got, err)
	}
}
