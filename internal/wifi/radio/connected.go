package radio

import (
	"context"
	"errors"

	"github.com/MustardSeedNetworks/roots/pkg/nl80211"

	wificapture "github.com/MustardSeedNetworks/seed/internal/wifi/capture"
)

// connected.go keeps a capture off a card that is on a network or joining one, for
// now (D-SEED-307). Giving a card back does not ask it.

// unconnected refuses card with ErrConnected. The kernel says that a card is on a
// network. That it is about to join one, only the network service knows.
func unconnected(ctx context.Context, h host, card nl80211.Interface) error {
	now, err := h.Link(card.Index)
	if err != nil {
		return err
	}
	joining := false
	if !now.joined {
		joining, err = h.Joining(ctx, card)
	}
	if now.joined || joining {
		return wificapture.ErrConnected
	}
	return err
}

// Connected reports whether a capture on card is refused with ErrConnected. A card
// that cannot be read is not: Enable says what is the matter with it.
func (r Radio) Connected(ctx context.Context, card string) bool {
	refused := false
	_ = r.step(ctx, func(ctx context.Context, h host) error {
		all, err := h.Interfaces(ctx)
		if err != nil {
			return err
		}
		if ifi, ok := find(all, card); ok {
			refused = errors.Is(unconnected(ctx, h, ifi), wificapture.ErrConnected)
		}
		return nil
	})
	return refused
}

// leftover reports whether a card is still to be given back. One that was, a moment
// ago, is about to join its network, though nothing says so yet.
func (r Radio) leftover(ctx context.Context) bool {
	if r.owed.get() != nil {
		return true
	}
	marked := false
	_ = r.step(ctx, func(ctx context.Context, h host) error {
		all, err := h.Interfaces(ctx)
		if err != nil {
			return err
		}
		if left, ok := find(all, MonitorName); ok {
			mark, linkErr := h.Link(left.Index)
			_, marked = parseLoan(mark.alias)
			return linkErr
		}
		return nil
	})
	return marked
}
