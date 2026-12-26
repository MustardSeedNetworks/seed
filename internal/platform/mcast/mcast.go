// Package mcast opens UDP sockets that listen to a multicast group.
package mcast

import (
	"net"

	"golang.org/x/net/ipv4"
	"golang.org/x/net/ipv6"
)

// Listen is [net.ListenMulticastUDP] that also hears senders on this computer
// on Windows. The net package turns IP_MULTICAST_LOOP off. On Linux and macOS
// that counts for what a socket sends, and this one only listens. On Windows it
// counts for the receiving socket, which then misses every local sender
// (https://learn.microsoft.com/windows/win32/winsock/ipproto-ip-socket-options).
func Listen(network string, ifi *net.Interface, group *net.UDPAddr) (*net.UDPConn, error) {
	conn, err := net.ListenMulticastUDP(network, ifi, group)
	if err != nil {
		return nil, err
	}
	if group.IP.To4() != nil {
		err = ipv4.NewPacketConn(conn).SetMulticastLoopback(true)
	} else {
		err = ipv6.NewPacketConn(conn).SetMulticastLoopback(true)
	}
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	return conn, nil
}
