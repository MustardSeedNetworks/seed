// SPDX-License-Identifier: BUSL-1.1

package app

import (
	"errors"
	"fmt"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/netif"
	"github.com/MustardSeedNetworks/seed/internal/network/ipconfig"
)

func TestOutcomeOfAFailedChange(t *testing.T) {
	t.Parallel()
	cause := errors.New("netsh")
	for from, want := range map[error]error{
		netif.ErrNoLink:         ipconfig.ErrNoLink,
		netif.ErrNotPossible:    ipconfig.ErrNotPossible,
		netif.ErrPutBack:        ipconfig.ErrPutBack,
		netif.ErrNoManager:      ipconfig.ErrNoManager,
		netif.ErrNotAllowed:     ipconfig.ErrNotAllowed,
		netif.ErrFixedBySystem:  ipconfig.ErrFixedBySystem,
		netif.ErrNoFixedAddress: ipconfig.ErrNoFixedAddress,
		netif.ErrNotPutBack:     ipconfig.ErrNotPutBack,
		netif.ErrAddressInUse:   ipconfig.ErrAddressInUse,
	} {
		if err := outcomeOf(fmt.Errorf("%w: %w", from, cause)); !errors.Is(err, want) || !errors.Is(err, cause) {
			t.Errorf("%v became %v", from, err)
		}
	}
	unfinished := fmt.Errorf("%w: %w; putting back: %w", netif.ErrNotPutBack, cause, netif.ErrNotPossible)
	err := outcomeOf(unfinished)
	if !errors.Is(err, ipconfig.ErrNotPutBack) || errors.Is(err, ipconfig.ErrNotPossible) {
		t.Errorf("a change that could not be undone became %v", err)
	}
	err = outcomeOf(fmt.Errorf("%w: %w", netif.ErrPutBack, netif.ErrAddressInUse))
	if !errors.Is(err, ipconfig.ErrPutBack) || !errors.Is(err, ipconfig.ErrAddressInUse) {
		t.Errorf("an address in use after which the settings are back became %v", err)
	}
	if _, ok := errors.AsType[*ipconfig.UnreadableError](outcomeOf(&netif.UnreadableError{Cause: cause})); !ok {
		t.Error("settings that cannot be read are not told apart")
	}
	if err = outcomeOf(cause); !errors.Is(err, cause) || errors.Is(err, ipconfig.ErrNotPutBack) {
		t.Errorf("a change that never began became %v", err)
	}
	if err = outcomeOf(nil); err != nil {
		t.Errorf("no failure became %v", err)
	}
}
