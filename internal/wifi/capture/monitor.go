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

// ErrCardUp means the card was switched on again during the capture, so the
// radio cannot be moved.
var ErrCardUp = errors.New("the Wi-Fi card was switched on again during the capture")

// Monitor is a radio on loan to a capture.
type Monitor interface {
	// Name is the network interface to capture on.
	Name() string
	// NextChannel moves the radio to the next channel. An error means it could
	// not be moved to any, ErrCardUp that TakeAgain may help.
	NextChannel(ctx context.Context) error
	// TakeAgain switches the card off again.
	TakeAgain(ctx context.Context) error
	// Removed reports whether someone else took the radio back by removing the
	// interface that Name returns.
	Removed(ctx context.Context) bool
	// GiveBack ends the loan and puts the card back on its network.
	GiveBack() error
}
