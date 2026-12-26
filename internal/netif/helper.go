// SPDX-License-Identifier: BUSL-1.1

package netif

import (
	"context"
	"errors"
	"fmt"
	"net/netip"

	"github.com/MustardSeedNetworks/seed/internal/ifaddress"
)

// Keep makes the address on trial permanent. One that is not valid means DHCP on
// trial. Only Linux has trials.
func (m *Manager) Keep(iface string, address netip.Prefix) error {
	return m.askHelper(ifaddress.Request{Op: ifaddress.Keep, Interface: iface, Address: address})
}

// EndTrial ends the trial. An address that was kept before it applies again.
func (m *Manager) EndTrial(iface string) error {
	return m.askHelper(ifaddress.Request{Op: ifaddress.End, Interface: iface})
}

// Reset takes away what Seed has set on the interface, on trial and kept.
func (m *Manager) Reset(iface string) error {
	return m.askHelper(ifaddress.Request{Op: ifaddress.Reset, Interface: iface})
}

func (m *Manager) askHelper(request ifaddress.Request) error {
	applier, _, err := m.accessTo(request.Interface)
	if err != nil {
		return err
	}
	return applier.AskHelper(request)
}

// AskHelper asks the root helper of Linux.
func (platformApplier) AskHelper(request ifaddress.Request) error { return askHelper(request) }

func askHelper(request ifaddress.Request) error {
	_, err := ifaddress.Ask(context.Background(), request)
	return outcomeOf(err)
}

// outcomeOf says what the helper's code means for the interface: it goes back
// itself, and every other refusal comes before a change.
func outcomeOf(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ifaddress.ErrInvalid):
		return fmt.Errorf("%w: %w", ErrInvalidConfig, err)
	case errors.Is(err, ifaddress.ErrUndone), errors.Is(err, ifaddress.ErrNoAddress):
		return fmt.Errorf("%w: %w", ErrPutBack, err)
	case errors.Is(err, ifaddress.ErrFailed):
		return fmt.Errorf("%w: %w", ErrNotPutBack, err)
	}
	return fmt.Errorf("%w: %w", ErrNotPossible, err)
}
