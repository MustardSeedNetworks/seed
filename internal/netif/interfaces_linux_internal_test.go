// SPDX-License-Identifier: BUSL-1.1

//go:build linux

package netif

import (
	"errors"
	"os"
	"testing"
)

// The packaged service is not root. It is told before the address is changed.
func TestWhatNeedsRootIsRefusedFirst(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root may do all of it")
	}
	if err := canSetDNS([]string{"10.1.0.53"}); !errors.Is(err, ErrNotPossible) {
		t.Errorf("DNS servers: %v", err)
	}
	if err := canSetDNS(nil); err != nil {
		t.Errorf("no DNS servers: %v", err)
	}
	if err := configureDHCPPlatform("lo"); !errors.Is(err, ErrNotPossible) {
		t.Errorf("DHCP: %v", err)
	}
}
