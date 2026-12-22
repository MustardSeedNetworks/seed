package api

// Staged TOTP enrolments, the same contract as roots pkg/totp's
// Authenticator but for many accounts: POST /auth/totp/setup stages a new
// secret in memory for the browser session that asked, and only
// POST /auth/totp/verify from that same session, with a valid code, within
// totpEnrolmentTTL, stores it. Nothing is written before then, so starting
// or abandoning setup never touches a secret in use, and a staged secret is
// never at rest.

import (
	"sync"
	"time"
)

// totpEnrolmentTTL bounds how long a staged secret waits for its first code,
// as roots pkg/totp does.
const totpEnrolmentTTL = 10 * time.Minute

type stagedTOTP struct {
	secret  string
	session string
	at      time.Time
}

// totpEnrolments holds at most one staged secret per account. Beginning again
// replaces it, from whichever of the account's sessions began.
type totpEnrolments struct {
	now func() time.Time

	mu     sync.Mutex
	staged map[string]stagedTOTP
}

func newTOTPEnrolments(now func() time.Time) *totpEnrolments {
	if now == nil {
		now = time.Now
	}
	return &totpEnrolments{now: now, staged: make(map[string]stagedTOTP)}
}

// stage records secret as username's enrolment, bound to session.
func (e *totpEnrolments) stage(username, session, secret string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.staged[username] = stagedTOTP{secret: secret, session: session, at: e.now()}
}

// secretFor returns the secret username staged from session, if it has not
// expired. Another session gets nothing and leaves the enrolment in place.
func (e *totpEnrolments) secretFor(username, session string) (string, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	st, ok := e.staged[username]
	if !ok {
		return "", false
	}
	if e.now().Sub(st.at) > totpEnrolmentTTL {
		delete(e.staged, username)
		return "", false
	}
	if session == "" || st.session != session {
		return "", false
	}
	return st.secret, true
}

// spend drops username's enrolment: once it is stored, once TOTP is removed,
// and when the account's sessions end (logout, password change, recovery).
func (e *totpEnrolments) spend(username string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	delete(e.staged, username)
}
