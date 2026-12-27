package api

// Sessions are roots pkg/session's: a 15-minute access token and a
// rotating refresh token in HttpOnly cookies, bound to the account's token
// version and held in memory, so a restart ends every one. The signing key is
// random per start for the same reason, which is why auth.jwt_secret is gone.

import (
	"context"
	"fmt"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/csrf"
	"github.com/MustardSeedNetworks/roots/pkg/session"
)

const (
	// sessionLifetime is the absolute life of a browser session from login.
	// Refreshing never extends it.
	sessionLifetime = 24 * time.Hour

	sessionIssuer = "seed"
	// sessionCookiePrefix names the cookies seed_access and seed_refresh.
	sessionCookiePrefix = "seed"
)

// newSessions builds the session manager over epoch, the account's token
// version, so every change that moves it ends that account's sessions.
func newSessions(epoch func(account string) uint64, csrfMgr *csrf.Manager) (*session.Manager, error) {
	key, err := session.NewKey()
	if err != nil {
		return nil, fmt.Errorf("session signing key: %w", err)
	}
	sessions, err := session.New(session.Config{
		Key:          key,
		Issuer:       sessionIssuer,
		CookiePrefix: sessionCookiePrefix,
		Lifetime:     sessionLifetime,
		Epoch: func(_ context.Context, account string) (uint64, error) {
			return epoch(account), nil
		},
		CSRF: csrfMgr,
	})
	if err != nil {
		return nil, fmt.Errorf("session manager: %w", err)
	}
	return sessions, nil
}
