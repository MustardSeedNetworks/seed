// SPDX-License-Identifier: BUSL-1.1

package tcpprobe

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/MustardSeedNetworks/seed/internal/platform/neterr"
)

const (
	sioTCPInitialRTO    = 0x98000011 // SIO_TCP_INITIAL_RTO
	noSYNRetransmission = 0xFE       // TCP_INITIAL_RTO_NO_SYN_RETRANSMISSIONS
	maxInitialRTT       = 0xFFFE     // the next one means "unspecified"

	// attempts is how often Dial tries within its limit.
	attempts = 2

	// refusalTakes is how long a refusal takes when Windows repeats, and a bit.
	refusalTakes = 3 * time.Second
)

// errRepeats is a Windows that does not let a program turn the repeats off.
var errRepeats = errors.New("cannot turn off the repeats of a connection attempt")

// initialRTO is TCP_INITIAL_RTO_PARAMETERS.
type initialRTO struct {
	rtt                   uint16
	maxSYNRetransmissions uint8
}

type outcome struct {
	conn net.Conn
	err  error
}

// Dial connects to address within limit.
//
// Windows asks a port that refused again, four times, and says so only after
// two seconds. Dial tells it not to repeat anything, so that a refusal counts at
// once. In return it tries again itself halfway through the limit, while the
// first attempt goes on: one lost packet must not make an open port look silent.
//
// Where the repeats cannot be turned off, it waits long enough for a refusal.
func Dial(ctx context.Context, address string, limit time.Duration) (net.Conn, error) {
	once := net.Dialer{Control: func(_, _ string, socket syscall.RawConn) error {
		return withoutRepeats(socket, limit)
	}}
	conn, err := dialTwice(ctx, limit, func(ctx context.Context) (net.Conn, error) {
		return once.DialContext(ctx, "tcp", address)
	})
	if errors.Is(err, errRepeats) {
		patient := net.Dialer{Timeout: max(limit, refusalTakes)}
		return patient.DialContext(ctx, "tcp", address)
	}
	return conn, err
}

func dialTwice(
	ctx context.Context, limit time.Duration, dial func(context.Context) (net.Conn, error),
) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	outcomes := make(chan outcome, attempts)
	try := func() {
		conn, err := dial(ctx)
		outcomes <- outcome{conn, err}
	}
	go try()
	open := 1
	again := time.NewTimer(limit / attempts)
	defer again.Stop()
	for {
		select {
		case <-again.C:
			open++
			go try()
		case got := <-outcomes:
			open--
			if got.err == nil || neterr.Refused(got.err) || open == 0 {
				go closeRest(outcomes, open)
				return got.conn, got.err
			}
		}
	}
}

func closeRest(outcomes <-chan outcome, open int) {
	for range open {
		if late := <-outcomes; late.conn != nil {
			_ = late.conn.Close()
		}
	}
}

// withoutRepeats makes Windows send one packet and wait for an answer until
// limit.
func withoutRepeats(socket syscall.RawConn, limit time.Duration) error {
	settings := initialRTO{
		rtt:                   uint16(min(limit.Milliseconds(), maxInitialRTT) & math.MaxUint16),
		maxSYNRetransmissions: noSYNRetransmission,
	}
	var setErr error
	err := socket.Control(func(fd uintptr) {
		var returned uint32
		setErr = windows.WSAIoctl(windows.Handle(fd), sioTCPInitialRTO,
			(*byte)(unsafe.Pointer(&settings)), uint32(unsafe.Sizeof(settings)), nil, 0, &returned, nil, 0)
	})
	if setErr != nil {
		return fmt.Errorf("%w: %w", errRepeats, setErr)
	}
	return err
}
