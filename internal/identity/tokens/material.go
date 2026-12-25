package tokens

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/identity/tokenshape"
)

// Prefix is the visible prefix that distinguishes a Seed personal-access
// token from a JWT or other Bearer value.
const Prefix = tokenshape.Prefix

// NameMaxLen caps the user-supplied label, which keeps rows compact and
// prevents UI overflow.
const NameMaxLen = 64

const (
	// idBytes is the random byte count of a token ID, its public handle.
	idBytes = 16
	// secretBytes is the random byte count of the secret after Prefix.
	secretBytes = 32
	// displayPrefix is how much of the plaintext is stored so a list can
	// identify the token without revealing it: Prefix and 5 more characters.
	displayPrefix = 12
)

// New generates a token for owner and returns its record with the plaintext,
// which is shown once and never stored. An empty scope inherits the owner's
// role.
func New(owner, name, scope string) (Record, string, error) {
	random := make([]byte, idBytes+secretBytes)
	if _, err := rand.Read(random); err != nil {
		return Record{}, "", err
	}
	plaintext := Prefix + hex.EncodeToString(random[idBytes:])
	return Record{
		ID:            hex.EncodeToString(random[:idBytes]),
		OwnerUsername: owner,
		Name:          name,
		TokenHash:     Hash(plaintext),
		Prefix:        plaintext[:displayPrefix],
		CreatedAt:     time.Now().UTC(),
		Scope:         scope,
	}, plaintext, nil
}

// Hash is the SHA-256 hex digest a token is stored and looked up by. It is
// not bcrypt or Argon2 because a token is high-entropy random: the goal is
// that a leaked database yields no usable token, not slowing down guesses.
func Hash(plaintext string) string {
	sum := sha256.Sum256([]byte(plaintext))
	return hex.EncodeToString(sum[:])
}
