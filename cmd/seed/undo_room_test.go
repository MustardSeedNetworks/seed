package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/update"
)

// Only a refusal for want of room is told to the updater, which then waits for it.
func TestTheUpdaterIsToldThatThereIsNoRoom(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		err  error
		told bool
	}{
		"no room":       {fmt.Errorf("open: %w", &update.NoRoomError{Place: "/", Need: 2, Free: 1}), true},
		"another cause": {errors.New("disk I/O error"), false},
	} {
		dir := t.TempDir()
		tellUpdaterNoRoom(dir, tc.err)
		if _, err := os.Stat(filepath.Join(dir, "update-no-room.json")); (err == nil) != tc.told {
			t.Errorf("%s: %v, want told = %v", name, err, tc.told)
		}
	}
}
