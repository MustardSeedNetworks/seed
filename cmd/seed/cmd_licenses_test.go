package main

import (
	"bytes"
	"errors"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/api"
)

// Only a release has the list, so a build by hand has to say that it has none.
func TestLicensesPrintsTheListOrSaysThereIsNone(t *testing.T) {
	want, wantErr := api.LicenseList()
	if wantErr != nil && !errors.Is(wantErr, api.ErrNoLicenseList) {
		t.Fatal(wantErr)
	}
	state := newCLIState()
	initLicensesCmd(state)
	var out bytes.Buffer
	state.rootCmd.SetOut(&out)
	state.rootCmd.SetErr(&bytes.Buffer{})
	state.rootCmd.SetArgs([]string{"licenses"})
	if err := state.rootCmd.Execute(); !errors.Is(err, wantErr) {
		t.Fatalf("licenses = %v, want %v", err, wantErr)
	}
	if wantErr == nil && !bytes.Equal(out.Bytes(), want) {
		t.Errorf("licenses printed %d bytes, want the list's %d", out.Len(), len(want))
	}
}
