// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"bytes"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/ifaddress/addresshelper"
)

func TestResetRefusesABadName(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer
	for _, name := range []string{"../eth0", "eth0\n", "-a"} {
		if err := resetAddresses(t.Context(), addresshelper.New(), []string{name}, &out); err == nil || out.Len() > 0 {
			t.Errorf("%q: %v, said %q", name, err, out.String())
		}
	}
}
