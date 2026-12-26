package dhcp

import (
	"context"
	"errors"
	"time"
)

// Why a renewal is refused, before anything changes. On Linux an
// ifaddress.CodeError says more.
var (
	ErrRenewUnsupported = errors.New("dhcp: nothing on this computer can renew the lease of the interface")
	ErrNoLease          = errors.New("dhcp: the interface has no lease to renew")
)

// renewTimeout bounds the renewal. A DHCP exchange that has not completed by
// then is not going to, and the operator is waiting on an HTTP response.
const renewTimeout = 30 * time.Second

// RenewLease forces the interface to renew its DHCP lease.
//
// This is a state-changing operation on the host's own networking: a renewal
// can return a different address, and on a misconfigured network it can leave
// the interface without one. Callers must gate it accordingly -- the HTTP
// surface puts it behind operator+ and CSRF.
//
// It runs to its end when ctx is canceled: it can cut the very connection that
// the request came over.
func RenewLease(ctx context.Context, interfaceName string) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), renewTimeout)
	defer cancel()

	return renewLeasePlatform(ctx, interfaceName)
}
