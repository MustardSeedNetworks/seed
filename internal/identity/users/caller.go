package users

import "context"

// Caller is the signed-in user a request speaks for, with the epoch of their
// session and the role they were admitted with.
type Caller struct {
	Username string
	Epoch    uint64
	Role     string
}

type callerKey struct{}

// WithCaller records whose session a change is made from. The user store makes
// a change to an account, its factors or its API tokens only while that session
// is in force and the user still has that role, and otherwise returns
// [ErrSessionEnded]. A request with an API token has the zero Caller, whose
// session is never in force. A change without a caller comes from the host, or
// from a setup, sign-in or recovery, where there is no session yet.
func WithCaller(ctx context.Context, c Caller) context.Context {
	return context.WithValue(ctx, callerKey{}, c)
}

// CallerFromContext returns the caller WithCaller recorded.
func CallerFromContext(ctx context.Context) (Caller, bool) {
	c, ok := ctx.Value(callerKey{}).(Caller)
	return c, ok
}
