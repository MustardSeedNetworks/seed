// SPDX-License-Identifier: BUSL-1.1

//go:build linux

package netif

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"slices"
	"time"

	"golang.org/x/sys/unix"
)

const (
	// As RFC 5227 has it, except that the wait after the last probe is shorter:
	// a device that is awake answers at once.
	probes        = 3
	probeInterval = time.Second

	probeSize   = 42 // an Ethernet header and an ARP message
	arpEthernet = 1
	arpRequest  = 1
	hwAddrLen   = 6
	ipv4Len     = 4
)

// inUse asks the network of iface whether something else has address, another
// interface of this computer among them. An address that iface has needs no
// question. Without a link, or on an interface that is not like Ethernet, there
// is no network to ask.
func inUse(iface string, address netip.Addr) (bool, error) {
	link, err := net.InterfaceByName(iface)
	if err != nil {
		return false, err
	}
	if link.Flags&net.FlagRunning == 0 || len(link.HardwareAddr) != hwAddrLen {
		return false, nil
	}
	has, err := link.Addrs()
	if err != nil {
		return false, err
	}
	if slices.ContainsFunc(has, func(a net.Addr) bool {
		prefix, parseErr := netip.ParsePrefix(a.String())
		return parseErr == nil && prefix.Addr() == address
	}) {
		return false, nil
	}
	conn, err := arpSocket(link.Index)
	if err != nil {
		return false, fmt.Errorf("ask whether %s is in use: %w", address, err)
	}
	defer func() { _ = conn.Close() }()

	for range probes {
		if _, err = conn.Write(arpProbe(link.HardwareAddr, address)); err != nil {
			return false, fmt.Errorf("ask whether %s is in use: %w", address, err)
		}
		used, heardErr := heard(conn, address, link.HardwareAddr)
		if heardErr != nil {
			return false, fmt.Errorf("ask whether %s is in use: %w", address, heardErr)
		}
		if used {
			return true, nil
		}
	}
	return false, nil
}

// heard listens until the next probe for a device with address, other than own.
func heard(conn *os.File, address netip.Addr, own net.HardwareAddr) (bool, error) {
	if err := conn.SetReadDeadline(time.Now().Add(probeInterval)); err != nil {
		return false, err
	}
	frame := make([]byte, probeSize)
	for {
		n, err := conn.Read(frame)
		if errors.Is(err, os.ErrDeadlineExceeded) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		if from, ok := arpSender(frame[:n], address); ok && !bytes.Equal(from, own) {
			return true, nil
		}
	}
}

// arpSocket sends and receives the ARP frames of one interface.
func arpSocket(index int) (*os.File, error) {
	protocol := binary.NativeEndian.Uint16(binary.BigEndian.AppendUint16(nil, unix.ETH_P_ARP))
	// Without a protocol until it is bound: otherwise it would hear the frames of
	// every interface in between.
	fd, err := unix.Socket(unix.AF_PACKET, unix.SOCK_RAW|unix.SOCK_NONBLOCK|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return nil, os.NewSyscallError("socket", err)
	}
	if err = unix.Bind(fd, &unix.SockaddrLinklayer{Protocol: protocol, Ifindex: index}); err != nil {
		_ = unix.Close(fd)
		return nil, os.NewSyscallError("bind", err)
	}
	return os.NewFile(uintptr(fd), "arp"), nil
}

// arpProbe asks for address without naming one of its own, so that no other
// device takes note of it.
func arpProbe(from net.HardwareAddr, address netip.Addr) []byte {
	frame := slices.Concat(bytes.Repeat([]byte{0xff}, hwAddrLen), from)
	frame = binary.BigEndian.AppendUint16(frame, unix.ETH_P_ARP)
	frame = binary.BigEndian.AppendUint16(frame, arpEthernet)
	frame = binary.BigEndian.AppendUint16(frame, unix.ETH_P_IP)
	frame = append(frame, hwAddrLen, ipv4Len)
	frame = binary.BigEndian.AppendUint16(frame, arpRequest)
	return slices.Concat(frame, from, make([]byte, ipv4Len), make([]byte, hwAddrLen), address.AsSlice())
}

// arpSender is the device that says in frame, an answer or a request, that it
// has address.
func arpSender(frame []byte, address netip.Addr) (net.HardwareAddr, bool) {
	const hardware, protocol, end = 22, 28, 32
	if len(frame) < probeSize || !bytes.Equal(frame[protocol:end], address.AsSlice()) {
		return nil, false
	}
	return net.HardwareAddr(frame[hardware:protocol]), true
}
