// SPDX-License-Identifier: BUSL-1.1

//go:build windows

package winnet

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"net"
	"net/netip"
	"runtime"
	"strconv"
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
	// HopLimit is what was left of the answer's hop limit, or -1 for IPv6, where
	// Windows does not say it.
	HopLimit int
	// RTT is measured here, as Go's own clock on Windows moves only every half
	// millisecond or more, and Windows gives whole milliseconds.
	RTT time.Duration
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

// The reply's place for IPv6: an ICMPV6_ECHO_REPLY starts with a packed
// IPV6_ADDRESS_EX, whose address follows the port and the flow, and its status comes
// after that, aligned to 4 bytes.
const (
	echo6Address = 6
	echo6Scope   = 22
	echo6Status  = 28
)

// echoReplyBuffer is a reply, its data, the 8 bytes of an ICMP error and an
// IO_STATUS_BLOCK, with room to spare.
const echoReplyBuffer = 256

// SendEcho sends one echo request that may pass at most hopLimit routers, and
// waits for the answer. It leaves from the address from, or from the one that the
// routing chooses if that is the zero Addr. It needs no raw socket.
func SendEcho(from, to netip.Addr, hopLimit int, timeout time.Duration) (Echo, error) {
	library := windows.NewLazySystemDLL("iphlpapi.dll")
	open, send := "IcmpCreateFile", library.NewProc("IcmpSendEcho2Ex")
	var source, destination *windows.RawSockaddrInet6
	if to.Is6() {
		open, send = "Icmp6CreateFile", library.NewProc("Icmp6SendEcho2")
		var err error
		if source, destination, err = socketAddresses(from, to); err != nil {
			return Echo{}, err
		}
	}
	if err := send.Find(); err != nil {
		return Echo{}, err
	}
	handle, _, err := library.NewProc(open).Call()
	if windows.Handle(handle) == windows.InvalidHandle {
		return Echo{}, fmt.Errorf("open ICMP: %w", err)
	}
	defer func() { _, _, _ = library.NewProc("IcmpCloseHandle").Call(handle) }()

	data := []byte("SEED")
	options := ipOptions{hopLimit: uint8(hopLimit & math.MaxUint8)}
	// In words, for the alignment of the structure.
	buffer := make([]uint64, echoReplyBuffer/wordSize)
	wait := uintptr(max(timeout.Milliseconds(), 1))
	clock, err := newCounter()
	if err != nil {
		return Echo{}, err
	}
	// Nothing but the call may come between the two readings: to look for an adapter or
	// a procedure can take longer than an answer from this network.
	var answers uintptr
	began := clock.read()
	if to.Is6() {
		answers, _, err = send.Call(handle, 0, 0, 0,
			uintptr(unsafe.Pointer(source)), uintptr(unsafe.Pointer(destination)),
			uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)), uintptr(unsafe.Pointer(&options)),
			uintptr(unsafe.Pointer(&buffer[0])), echoReplyBuffer, wait)
	} else {
		answers, _, err = send.Call(handle, 0, 0, 0, ipv4Word(from), ipv4Word(to),
			uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)), uintptr(unsafe.Pointer(&options)),
			uintptr(unsafe.Pointer(&buffer[0])), echoReplyBuffer, wait)
	}
	rtt := clock.between(began, clock.read())
	if answers == 0 {
		if errors.Is(err, errRequestTimedOut) {
			return Echo{}, ErrNoEcho
		}
		return Echo{}, fmt.Errorf("echo request to %s: %w", to, err)
	}
	defer runtime.KeepAlive(buffer)
	if to.Is6() {
		answer := echo6(unsafe.Slice((*byte)(unsafe.Pointer(&buffer[0])), echoReplyBuffer))
		answer.RTT = rtt
		return answer, nil
	}
	reply := *(*icmpEchoReply)(unsafe.Pointer(&buffer[0]))
	var address [4]byte
	binary.NativeEndian.PutUint32(address[:], reply.address)
	return Echo{
		From: netip.AddrFrom4(address), Status: EchoStatus(reply.status), HopLimit: int(reply.options.hopLimit),
		RTT: rtt,
	}, nil
}

// counter is Windows' precise clock.
type counter struct {
	proc      *windows.LazyProc
	frequency int64
}

// newCounter gets everything ready, so that read is only one call.
func newCounter() (counter, error) {
	kernel := windows.NewLazySystemDLL("kernel32.dll")
	c := counter{proc: kernel.NewProc("QueryPerformanceCounter")}
	if err := c.proc.Find(); err != nil {
		return counter{}, err
	}
	frequency := kernel.NewProc("QueryPerformanceFrequency")
	if ok, _, err := frequency.Call(uintptr(unsafe.Pointer(&c.frequency))); ok == 0 {
		return counter{}, fmt.Errorf("read the clock's frequency: %w", err)
	}
	return c, nil
}

// read cannot fail on any Windows that Go runs on.
func (c counter) read() int64 {
	var ticks int64
	_, _, _ = c.proc.Call(uintptr(unsafe.Pointer(&ticks)))
	return ticks
}

// between is never 0, which means no measurement on the page.
func (c counter) between(began, ended int64) time.Duration {
	elapsed := float64(ended-began) / float64(c.frequency)
	return max(time.Duration(elapsed*float64(time.Second)), 1)
}

// echo6 reads an ICMPV6_ECHO_REPLY.
func echo6(reply []byte) Echo {
	from := netip.AddrFrom16([16]byte(reply[echo6Address:echo6Scope]))
	return Echo{From: from, Status: EchoStatus(binary.NativeEndian.Uint32(reply[echo6Status:])), HopLimit: -1}
}

// ipv4Word is an address as Windows' IPAddr, 0 for the zero Addr.
func ipv4Word(addr netip.Addr) uintptr {
	if !addr.Is4() {
		return 0
	}
	bytes := addr.As4()
	return uintptr(binary.NativeEndian.Uint32(bytes[:]))
}

func socketAddresses(from, to netip.Addr) (*windows.RawSockaddrInet6, *windows.RawSockaddrInet6, error) {
	if !from.IsValid() {
		from = netip.IPv6Unspecified()
	}
	source, err := socketAddress(from)
	if err != nil {
		return nil, nil, err
	}
	destination, err := socketAddress(to)
	return source, destination, err
}

// socketAddress is addr as a sockaddr_in6. Its zone is an interface's name or number.
func socketAddress(addr netip.Addr) (*windows.RawSockaddrInet6, error) {
	address := &windows.RawSockaddrInet6{Family: windows.AF_INET6, Addr: addr.As16()}
	if zone := addr.Zone(); zone != "" {
		index, err := strconv.ParseUint(zone, 10, 32)
		if err != nil {
			iface, nameErr := net.InterfaceByName(zone)
			if nameErr != nil {
				return nil, fmt.Errorf("zone of %s: %w", addr, nameErr)
			}
			index = uint64(max(iface.Index, 0))
		}
		address.Scope_id = uint32(index)
	}
	return address, nil
}
