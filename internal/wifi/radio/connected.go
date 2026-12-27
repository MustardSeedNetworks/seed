package radio

import (
	"context"
	"errors"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/nl80211"

	wificapture "github.com/MustardSeedNetworks/seed/internal/wifi/capture"
)

// connected.go keeps a capture off a card that is on a network, joining one or just
// given back, for now (D-SEED-307). Giving a card back asks none of it.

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

// restAfterGiveBack is how long a card that went back is not taken again. It is
// about to join its network by then, though nothing may say so yet.
const restAfterGiveBack = 30 * time.Second

// Rest is how much longer Enable refuses card with ErrReleased.
func (r Radio) Rest(card string) time.Duration {
	r.owed.mu.Lock()
	defer r.owed.mu.Unlock()
	at, ok := r.owed.back[card]
	if !ok {
		return 0
	}
	return max(0, restAfterGiveBack-time.Since(at))
}

// GivenBack records that card went back just now.
func (r Radio) GivenBack(card string) {
	r.owed.mu.Lock()
	defer r.owed.mu.Unlock()
	if r.owed.back == nil {
		r.owed.back = map[string]time.Time{}
	}
	r.owed.back[card] = time.Now()
}
