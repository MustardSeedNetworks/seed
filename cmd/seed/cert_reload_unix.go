// SPDX-License-Identifier: BUSL-1.1

//go:build !windows

package main

import (
	"os"
	"os/signal"
	"syscall"
)

// notifyCertReload delivers SIGHUP to ch: a certificate renewer sends it to
// have the listener serve the new pair now instead of at its next file poll.
func notifyCertReload(ch chan<- os.Signal) {
	signal.Notify(ch, syscall.SIGHUP)
}
