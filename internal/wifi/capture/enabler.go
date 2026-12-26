package wificapture

import "context"

// Enabler takes a Wi-Fi card's radio for monitor mode. It disconnects the card
// from its network, so it is used only when the operator asks for it.
type Enabler interface {
	// Enable takes the radio of card and returns the monitor interface to
	// capture on. A radio it could not take is as it was.
	Enable(ctx context.Context, card string) (Monitor, error)
}
