package resolve

import (
	"context"
	"net"
	"time"
)

// endWith makes conn's reads and writes fail as soon as ctx ends, which a
// deadline set beforehand does not: a stop would otherwise wait out the reply
// timeout of a device that never answers. It is called after the deadline is
// set, and the caller calls the returned func when it is done with conn.
func endWith(ctx context.Context, conn net.Conn) func() bool {
	return context.AfterFunc(ctx, func() { _ = conn.SetDeadline(time.Now()) })
}
