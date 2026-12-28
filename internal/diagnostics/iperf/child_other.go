//go:build !windows

package iperf

import "os"

// endWithSeed has nothing to do here: systemd and launchd end what a service leaves
// behind. Only the server of a Seed that somebody started by hand outlives its being
// killed, and the next start names it ([PortHeldError]).
func endWithSeed(*os.Process) func() { return func() {} }
