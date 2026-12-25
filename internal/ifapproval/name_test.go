// SPDX-License-Identifier: BUSL-1.1

package ifapproval_test

import (
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/ifapproval"
)

func TestLinuxNames(t *testing.T) {
	t.Parallel()
	for name, ok := range map[string]bool{
		"eth0": true, "eth0.10": true, "eth0.10.20": true, "br-lan": true, "wlp2s0": true, "_x": true, "a": true,
		"enx001122334455": true, "enx0011223344556": false,
		"": false, ".": false, "..": false, ".eth0": false, "eth0.": false, "eth0..1": false, "-eth0": false,
		"eth0/1": false, "../eth0": false, "eth0:1": false, "eth 0": false, "eth0\n": false, "eth0\n[Match]": false,
		"eth%i": false, `eth\x2d`: false, "é0": false, "eth*": false,
	} {
		if err := ifapproval.CheckLinuxName(name); (err == nil) != ok {
			t.Errorf("%q: %v, want it to be allowed: %t", name, err, ok)
		}
	}
}
