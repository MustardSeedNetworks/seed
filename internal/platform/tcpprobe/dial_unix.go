// SPDX-License-Identifier: BUSL-1.1

//go:build !windows

package tcpprobe

import (
	"context"
	"net"
	"time"
)

// Dial connects to address within limit.
func Dial(ctx context.Context, address string, limit time.Duration) (net.Conn, error) {
	dialer := net.Dialer{Timeout: limit}
	return dialer.DialContext(ctx, "tcp", address)
}
