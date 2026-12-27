package wificapture

import (
	"context"
	"errors"
)

// ErrNotGivenBack means a Wi-Fi card Seed took is still off its network. The
// error that wraps it names the command that gives the card back by hand.
var ErrNotGivenBack = errors.New("the Wi-Fi card was not given back")

// ErrCutOff means a start that failed had taken the card off its network by
// then.
var ErrCutOff = errors.New("the Wi-Fi card was off its network meanwhile")

// ErrCardUp means something else switched the card on during the capture, so the
// radio cannot be moved.
var ErrCardUp = errors.New("something else switched the Wi-Fi card on during the capture")

// ErrRadioBusy is ErrCardUp for another use of the card's radio, as by Wi-Fi Direct.
var ErrRadioBusy = errors.New("something else uses the radio of the Wi-Fi card during the capture")

// ErrConnected means the card is on a network, or joining or leaving one.
var ErrConnected = errors.New("a capture runs only on a Wi-Fi card that is not connected; " +
	"disconnect this card from its network first, or use a second Wi-Fi adapter")

// ErrReleased means the card was given back moments ago.
var ErrReleased = errors.New("the Wi-Fi card was released moments ago; start the capture again in half a minute")

// Monitor is a radio on loan to a capture.
type Monitor interface {
	// Name is the network interface to capture on.
	Name() string
	// NextChannel moves the radio to the next channel. An error means it could
	// not be moved to any, ErrCardUp or ErrRadioBusy that something else has it.
	NextChannel(ctx context.Context) error
	// Removed reports whether someone else took the radio back by removing the
	// interface that Name returns.
	Removed(ctx context.Context) bool
	// GiveBack ends the loan and puts the card back on its network.
	GiveBack() error
}
