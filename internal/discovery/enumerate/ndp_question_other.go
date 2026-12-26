//go:build !darwin

package enumerate

import "net"

// newNDPQuestion needs no socket after the datagram: the neighbour table lists an address
// for which nobody answers as FAILED.
func newNDPQuestion(conn *net.UDPConn) ndpQuestion {
	_ = conn.Close()
	return ndpQuestion{gaveUp: func() bool { return false }, end: func() {}}
}
