//go:build darwin

package enumerate

import (
	"errors"
	"net"
	"sync/atomic"
	"time"

	"golang.org/x/sys/unix"
)

// ndpTriesFor is less than the time for which macOS asks: three times, once a second,
// and the first second can be a short one.
const ndpTriesFor = 2 * time.Second

// newNDPQuestion waits for the error that macOS reports to the sender when nobody
// answers for the address, after 2.3 to 3.1 s as measured on macOS 27.4. If another
// program asks for the same address meanwhile, only that one is told.
func newNDPQuestion(conn *net.UDPConn) ndpQuestion {
	var gaveUp atomic.Bool
	sent := time.Now()
	go func() {
		_, err := conn.Read(make([]byte, 1))
		gaveUp.Store(nobodyThere(time.Since(sent), err))
	}()
	return ndpQuestion{gaveUp: gaveUp.Load, end: func() { _ = conn.Close() }}
}

// nobodyThere reports whether err, which came so long after the question, says that
// macOS asked and nobody answered. One that comes at once is a refusal to send, as
// without the Local Network permission, and says nothing.
func nobodyThere(after time.Duration, err error) bool {
	return errors.Is(err, unix.EHOSTUNREACH) && after >= ndpTriesFor
}
