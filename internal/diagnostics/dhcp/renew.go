package dhcp

import (
	"context"
	"errors"
	"time"
)

// Why a renewal is refused, before anything changes: no network manager that
// Seed knows runs the interface, the system does not allow Seed to ask for it,
// or the interface has no address from DHCP. The first two occur on Linux.
var (
	ErrRenewUnsupported = errors.New("dhcp: nothing on this computer can renew the lease of the interface")
	ErrRenewNotAllowed  = errors.New("dhcp: the system does not allow Seed to renew the lease")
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
