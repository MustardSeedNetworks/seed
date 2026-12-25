// SPDX-License-Identifier: BUSL-1.1

//go:build windows

package winnet

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"net/netip"
	"runtime"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// EchoStatus is an IP_STATUS code, what became of an echo request.
type EchoStatus uint32

const (
	// EchoReply is an answer from the destination.
	EchoReply EchoStatus = 0
	// EchoExpired is a router that dropped the request because of its hop limit.
	EchoExpired EchoStatus = 11013

	// Every status from net unreachable to port unreachable.
	echoNetUnreachable  EchoStatus = 11002
	echoPortUnreachable EchoStatus = 11005
)

// Unreachable reports whether someone answered that the request cannot arrive.
func (s EchoStatus) Unreachable() bool { return s >= echoNetUnreachable && s <= echoPortUnreachable }

// errRequestTimedOut is IP_REQ_TIMED_OUT.
const errRequestTimedOut = windows.Errno(11010)

// ErrNoEcho means that nobody answered in time.
var ErrNoEcho = errors.New("no answer to the echo request")

// Echo is an answer to an echo request and who gave it.
type Echo struct {
	From   netip.Addr
	Status EchoStatus
}

// ipOptions is IP_OPTION_INFORMATION.
type ipOptions struct {
	hopLimit, service, flags, size uint8
	data                           uintptr
}

// icmpEchoReply is ICMP_ECHO_REPLY.
type icmpEchoReply struct {
	address, status, roundTrip uint32
	size, reserved             uint16
	data                       uintptr
	options                    ipOptions
}

// echoReplyBuffer is a reply, its data and the 8 bytes of an ICMP error, with
// room to spare.
const echoReplyBuffer = 256

// SendEcho sends one echo request that may pass at most hopLimit routers, and
// waits for the answer. It needs no raw socket.
func SendEcho(to netip.Addr, hopLimit int, timeout time.Duration) (Echo, error) {
	if !to.Is4() {
		return Echo{}, fmt.Errorf("echo request to %s: %w", to, windows.WSAEAFNOSUPPORT)
	}
	library := windows.NewLazySystemDLL("iphlpapi.dll")
	handle, _, err := library.NewProc("IcmpCreateFile").Call()
	if windows.Handle(handle) == windows.InvalidHandle {
		return Echo{}, fmt.Errorf("open ICMP: %w", err)
	}
	defer func() { _, _, _ = library.NewProc("IcmpCloseHandle").Call(handle) }()

	address, data := to.As4(), []byte("SEED")
	options := ipOptions{hopLimit: uint8(hopLimit & math.MaxUint8)}
	// In words, for the alignment of the structure.
	buffer := make([]uint64, echoReplyBuffer/wordSize)
	answers, _, err := library.NewProc("IcmpSendEcho2").Call(handle, 0, 0, 0,
		uintptr(binary.NativeEndian.Uint32(address[:])),
		uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)), uintptr(unsafe.Pointer(&options)),
		uintptr(unsafe.Pointer(&buffer[0])), echoReplyBuffer, uintptr(max(timeout.Milliseconds(), 1)))
	if answers == 0 {
		if errors.Is(err, errRequestTimedOut) {
			return Echo{}, ErrNoEcho
		}
		return Echo{}, fmt.Errorf("echo request to %s: %w", to, err)
	}
	reply := *(*icmpEchoReply)(unsafe.Pointer(&buffer[0]))
	runtime.KeepAlive(buffer)
	var from [4]byte
	binary.NativeEndian.PutUint32(from[:], reply.address)
	return Echo{From: netip.AddrFrom4(from), Status: EchoStatus(reply.status)}, nil
}
