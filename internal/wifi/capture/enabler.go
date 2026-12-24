package wificapture

import "context"

// Enabler takes a Wi-Fi card's radio for monitor mode before capture opens it.
// It disconnects the card from its network, so it is used only when the
// operator asks for it; otherwise capture is bring-your-own monitor.
type Enabler interface {
	// Enable takes the radio of iface and returns the monitor interface to
	// capture on. A radio it could not take is as it was.
	Enable(ctx context.Context, iface string) (Monitor, error)
}

// ownMonitor is an interface the operator put in monitor mode: its channel and
// its fate are theirs.
type ownMonitor string

func (m ownMonitor) Name() string { return string(m) }

func (ownMonitor) NextChannel(context.Context) error { return nil }

func (ownMonitor) TakeAgain(context.Context) error { return nil }

func (ownMonitor) GiveBack() error { return nil }
