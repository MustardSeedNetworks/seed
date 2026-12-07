package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/MustardSeedNetworks/foundation/pkg/apierr"

	"github.com/MustardSeedNetworks/foundation/pkg/lockout"
	fndpw "github.com/MustardSeedNetworks/foundation/pkg/password"
)

// Hashing caps for every Argon2 derivation a caller can trigger: the login
// check, setup, recovery and password changes. Each derivation holds 64 MiB,
// so four at once bound the worst case at 256 MiB; one address may hold two.
const (
	hashesPerClient = 2
	hashesGlobal    = 4
	hashWait        = 5 * time.Second
	hashBusyRetry   = 5 * time.Second // the Retry-After on a refused hash

	// guardMaxFailures and guardLockFor satisfy lockout.New; seed never uses
	// the guard's account counter (see newHashGuard).
	guardMaxFailures = 5
	guardLockFor     = 15 * time.Minute
)

// newHashGuard builds the guard whose Hash method enforces those caps. Seed
// uses only its hashing caps: per-user lockout lives in the users table, so
// the guard's own single-account counter is never consulted. lockout.New
// requires the counter limits anyway.
func newHashGuard() *lockout.Guard {
	g, err := lockout.New(lockout.Config{
		MaxFailures:           guardMaxFailures,
		LockDuration:          guardLockFor,
		MaxVerifiesPerClient:  hashesPerClient,
		MaxConcurrentVerifies: hashesGlobal,
		VerifyWait:            hashWait,
	})
	if err != nil {
		// The limits are constants above; a refusal is a programming error.
		panic(fmt.Sprintf("hash guard: %v", err))
	}
	return g
}

// hashPassword derives the stored hash for password under the hashing caps.
// client is the caller's address as the rate limiter sees it.
func (s *Server) hashPassword(ctx context.Context, client, password string) (string, error) {
	var hash string
	err := s.hashGuard.Hash(ctx, client, func() error {
		var hashErr error
		hash, hashErr = fndpw.Hash(password)
		return hashErr
	})
	return hash, err
}

// writeHashBusy answers a request refused because no hashing slot was free.
func writeHashBusy(w http.ResponseWriter, r *http.Request) {
	writeErr(
		w,
		r,
		apierr.New(apierr.RateLimited, "Too many password operations are in progress, so this one was not started.",
			"Wait a few seconds and try again.").WithRetryAfter(hashBusyRetry),
	)
}

// isHashBusy reports whether err is the hashing caps refusing a slot.
func isHashBusy(err error) bool { return errors.Is(err, lockout.ErrBusy) }
