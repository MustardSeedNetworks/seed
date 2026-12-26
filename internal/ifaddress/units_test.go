// SPDX-License-Identifier: BUSL-1.1

package ifaddress_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/ifaddress"
)

// The units repeat what the program says, and the package has to carry each.
func TestTheUnits(t *testing.T) {
	t.Parallel()
	read := func(path string) string {
		text, err := os.ReadFile(filepath.Join("..", "..", path))
		if err != nil {
			t.Fatal(err)
		}
		return string(text)
	}
	units, err := filepath.Glob("../../deploy/systemd/seed-interface-*")
	if err != nil || len(units) == 0 {
		t.Fatalf("no units: %v", err)
	}
	release := read(".goreleaser.yml")
	for _, unit := range units {
		name := filepath.Base(unit)
		if !strings.Contains(release, "dst: /usr/lib/systemd/system/"+name+"\n") {
			t.Errorf("the package does not have %s", name)
		}
	}
	for unit, want := range map[string]string{
		"seed-interface-revert@.service":  fmt.Sprintf("\nRuntimeMaxSec=%dmin\n", int(ifaddress.Trial.Minutes())+4),
		"seed-interface-address@.service": fmt.Sprintf("\nRuntimeMaxSec=%d\n", int(ifaddress.AnswerTimeout.Seconds())),
		// Many changes at once must not end the check.
		"seed-interface-check.service":  "\nStartLimitIntervalSec=0\n",
		"seed-interface-check.path":     "\nTriggerLimitIntervalSec=0\n",
		"seed-interface-address.socket": "\nListenStream=" + ifaddress.SocketPath + "\n",
	} {
		if text := read("deploy/systemd/" + unit); !strings.Contains(text, want) {
			t.Errorf("%s does not have %q", unit, want)
		}
	}
}
