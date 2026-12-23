// Package mfa owns the second-factor entities of the identity surface
// (ADR-0024): the registered WebAuthn authenticator, its not-found sentinel,
// and the Store port the MFA handlers persist factors through. The database
// implements Store, wired by the composition root, so internal/api handlers
// enrol and verify factors without reaching the database (seed#2750).
package mfa

import (
	"context"
	"errors"
	"time"
)

// Store persists a user's second factors: the TOTP secret and enabled flag on
// the user, and the user's registered WebAuthn credentials. Every method but
// Available assumes Available reported true.
type Store interface {
	Available() bool
	EnrolTOTP(ctx context.Context, username, secret string) error
	DisableTOTP(ctx context.Context, username string) error
	GetTOTP(ctx context.Context, username string) (secret string, enabled bool, err error)
	PasskeyStore
	Resetter
}

// PasskeyStore persists users' registered WebAuthn credentials.
type PasskeyStore interface {
	AddWebAuthnCredential(ctx context.Context, userID int64, cred WebAuthnCredential) (int64, error)
	ListWebAuthnCredentials(ctx context.Context, userID int64) ([]WebAuthnCredential, error)
	WebAuthnCredentialOwner(ctx context.Context, credentialID []byte) (username string, err error)
	UpdateWebAuthnCredential(ctx context.Context, credentialID, record []byte) error
	RenameWebAuthnCredential(ctx context.Context, userID int64, credentialID []byte, name string) error
	DeleteWebAuthnCredential(ctx context.Context, userID int64, credentialID []byte) error
}

// Resetter holds the writes that replace how an account signs in and end its
// sessions, each in one durable write. Both
// return users.ErrUserNotFound for an unknown name.
type Resetter interface {
	// ClaimAdmin is behind recovery and first-run setup over a kept database:
	// whoever proved control of the host sets the password, and the account
	// becomes an active, unlocked admin whatever it was before.
	ClaimAdmin(ctx context.Context, username, hash string) error
	// ResetSignIn makes the parts of reset it is asked for and returns the
	// factors it removed.
	ResetSignIn(ctx context.Context, username string, reset SignInReset) (Factors, error)
}

// SignInReset is what to reset of how an account signs in.
type SignInReset struct {
	PasswordHash string // empty keeps the password
	Factors      bool   // remove the authenticator app and every passkey
	// Tokens revokes the API tokens. An administrator's reset sets it, since it
	// may be taking the account back from the person who made them.
	Tokens bool
}

// Factors counts the second factors an account has.
type Factors struct {
	TOTP     bool `json:"totp"`
	Passkeys int  `json:"passkeys"`
}

// ErrTOTPEnrolled is returned by EnrolTOTP when the user already has TOTP
// on: a new secret never silently replaces the one in use.
var ErrTOTPEnrolled = errors.New("totp already enrolled")

// ErrCredentialNotFound is returned when a WebAuthn credential lookup
// finds no matching row. Rename and delete also return it for a credential
// another user owns, so one account cannot learn another's passkey IDs.
var ErrCredentialNotFound = errors.New("webauthn credential not found")

// WebAuthnCredential is a single registered authenticator. A user may have
// several. Record is the complete credential as roots/pkg/passkey
// serializes it; the store keeps it opaque and indexes it by CredentialID.
type WebAuthnCredential struct {
	ID           int64
	UserID       int64
	CredentialID []byte // raw credential ID bytes (NOT base64-encoded)
	Name         string // the label its owner gave it
	Record       []byte
	CreatedAt    time.Time
	LastUsedAt   *time.Time
}
