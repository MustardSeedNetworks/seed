// SPDX-License-Identifier: BUSL-1.1

package auth

// identity_context.go carries the authenticated caller's identity — username
// and, for a personal access token, the token's role cap — on the request
// context.
//
// #2632: both used to ride on request headers (X-Username, X-Token-Scope) that
// the middleware set and the role gate read back. A header is writable by the
// caller, so any route that reached a handler without passing through the
// middleware handed the role gate whatever the client had typed. The context
// key is unexported and untyped-collidable, so only this package can set it.

import (
	"context"

	"github.com/MustardSeedNetworks/roots/pkg/session"

	"github.com/MustardSeedNetworks/seed/internal/identity/users"
)

// usernameKey addresses the authenticated caller's username.
const usernameKey contextKey = "username"

// tokenScopeKey addresses the role cap of the personal access token that
// authenticated the request, if one did.
const tokenScopeKey contextKey = "token_scope"

// WithUsername returns a context carrying the authenticated caller's username.
// Set only after a credential has been validated.
func WithUsername(ctx context.Context, username string) context.Context {
	return context.WithValue(ctx, usernameKey, username)
}

// UsernameFromContext returns the authenticated caller's username, or "" when
// the request did not come through an authenticating middleware. Callers must
// read "" as "no caller" — never as a caller worth looking up.
func UsernameFromContext(ctx context.Context) string {
	username, _ := ctx.Value(usernameKey).(string)
	return username
}

// WithTokenScope returns a context carrying a personal access token's role cap.
func WithTokenScope(ctx context.Context, scope string) context.Context {
	return context.WithValue(ctx, tokenScopeKey, scope)
}

// TokenScopeFromContext returns the role cap of the personal access token that
// authenticated the request. ok is false when the request has no cap.
func TokenScopeFromContext(ctx context.Context) (string, bool) {
	scope, ok := ctx.Value(tokenScopeKey).(string)
	return scope, ok
}

const sessionKey contextKey = "session"

// WithSession records the verified browser session behind a request, for the
// handlers and for the user store's own check. The store refuses every change
// until the caller's role is recorded too ([users.WithCaller]).
func WithSession(ctx context.Context, claims session.Claims) context.Context {
	ctx = users.WithCaller(ctx, users.Caller{Username: claims.Username, Epoch: claims.Epoch})
	return context.WithValue(ctx, sessionKey, claims)
}

// SessionFromContext returns the browser session the middleware verified, if
// the request came from one.
func SessionFromContext(ctx context.Context) (session.Claims, bool) {
	claims, ok := ctx.Value(sessionKey).(session.Claims)
	return claims, ok
}
