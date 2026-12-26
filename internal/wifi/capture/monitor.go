package wificapture

import "errors"

// ErrNotGivenBack means a Wi-Fi card Seed took is still off its network. The
// error that wraps it names the command that gives the card back by hand.
var ErrNotGivenBack = errors.New("the Wi-Fi card was not given back")

// ErrCutOff means a start that failed had taken the card off its network by
// then.
var ErrCutOff = errors.New("the Wi-Fi card was off its network meanwhile")

// Monitor is a radio on loan to a capture.
type Monitor interface {
	// Name is the network interface to capture on.
	Name() string
	// GiveBack ends the loan and puts the card back on its network.
	GiveBack() error
}
