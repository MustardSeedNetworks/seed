// SPDX-License-Identifier: BUSL-1.1

// Package licensetest writes sealed activation state the way the roots
// manager does, so tests can stand up the expired and forged licence files
// that no manager call produces. The file is sealed with the device
// fingerprint and the policy salt, both readable by any local process, which
// is why a forged file is a real input and worth testing against.
package licensetest

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	fnd "github.com/MustardSeedNetworks/roots/pkg/license"
	"github.com/MustardSeedNetworks/roots/pkg/securedir"

	"github.com/MustardSeedNetworks/seed/internal/license"
)

// Path is where a manager rooted at dir reads its state.
func Path(dir string) string {
	return filepath.Join(dir, license.Policy().LicenseFileName)
}

// WriteState seals st into dir for the next manager rooted there to load.
func WriteState(t testing.TB, dir string, st license.ActivationState) {
	t.Helper()

	fp, fpErr := fnd.GenerateFingerprint()
	if fpErr != nil {
		t.Fatalf("fingerprint: %v", fpErr)
	}
	plain, marshalErr := json.Marshal(st)
	if marshalErr != nil {
		t.Fatalf("marshal state: %v", marshalErr)
	}

	key := sha256.Sum256([]byte(fp.Hash() + license.Policy().EncryptionSalt))
	block, blockErr := aes.NewCipher(key[:])
	if blockErr != nil {
		t.Fatalf("cipher: %v", blockErr)
	}
	gcm, gcmErr := cipher.NewGCM(block)
	if gcmErr != nil {
		t.Fatalf("gcm: %v", gcmErr)
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, randErr := rand.Read(nonce); randErr != nil {
		t.Fatalf("nonce: %v", randErr)
	}
	sealed := base64.StdEncoding.EncodeToString(gcm.Seal(nonce, nonce, plain, nil))

	if writeErr := os.WriteFile(Path(dir), []byte(sealed), 0o600); writeErr != nil {
		t.Fatalf("write state: %v", writeErr)
	}
}

// Issuer signs licence keys with an ephemeral key. The production key cannot
// sign in a test, and only a signed licence reaches the expiry and device
// checks.
type Issuer struct {
	// Verifier trusts this issuer and nobody else.
	Verifier *license.Verifier

	key ed25519.PrivateKey
}

// NewIssuer returns an issuer with a key of its own.
func NewIssuer(t testing.TB) Issuer {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	return Issuer{Verifier: fnd.NewVerifier(pub, license.Policy()), key: priv}
}

// Key issues a licence key for tier; exp zero is perpetual.
func (i Issuer) Key(t testing.TB, tier license.Tier, exp time.Time) string {
	t.Helper()
	key, err := Key(i.key, tier, exp)
	if err != nil {
		t.Fatalf("sign the license: %v", err)
	}
	return key
}

// Sign is a key with exactly this payload, whatever Seed's policy says of it.
func (i Issuer) Sign(t testing.TB, payload fnd.Payload) string {
	t.Helper()
	key, err := sign(i.key, payload)
	if err != nil {
		t.Fatalf("sign the license: %v", err)
	}
	return key
}

// Manager loads the license in dir and accepts this issuer's keys.
func (i Issuer) Manager(t testing.TB, dir string) *license.Manager {
	t.Helper()
	mgr, err := fnd.NewManagerWithDir(i.Verifier, license.Policy(), dir, securedir.Options{})
	if err != nil {
		t.Fatalf("license manager: %v", err)
	}
	return mgr
}

// Key is a licence key for tier signed with priv; exp zero is perpetual.
func Key(priv ed25519.PrivateKey, tier license.Tier, exp time.Time) (string, error) {
	_, code, ok := license.Policy().FeaturesForTier(int(tier))
	if !ok {
		return "", fmt.Errorf("tier %s has no product code", tier)
	}
	payload := fnd.Payload{
		Version:  1,
		Product:  license.Policy().ProductName,
		Code:     code,
		Serial:   "TEST",
		Tier:     int(tier),
		IssuedAt: time.Now().Add(-time.Hour).Unix(),
	}
	if !exp.IsZero() {
		payload.ExpiresAt = exp.Unix()
	}
	return sign(priv, payload)
}

func sign(priv ed25519.PrivateKey, payload fnd.Payload) (string, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	encode := base64.RawURLEncoding.EncodeToString
	return "MSN1." + encode(raw) + "." + encode(ed25519.Sign(priv, raw)), nil
}

// PaidManager loads a manager over a paid licence for tier, sealed in a fresh
// directory and signed by an [Issuer] the manager trusts; exp zero is
// perpetual.
func PaidManager(t testing.TB, tier license.Tier, exp time.Time, deviceHash string) *license.Manager {
	t.Helper()

	issuer, dir := NewIssuer(t), t.TempDir()
	WriteState(t, dir, license.ActivationState{
		LicenseKey:  issuer.Key(t, tier, exp),
		DeviceHash:  deviceHash,
		ActivatedAt: time.Now().Add(-time.Hour),
	})
	mgr := issuer.Manager(t, dir)
	if status := mgr.LoadStatus(); status != fnd.StatusLoaded {
		t.Fatalf("LoadStatus = %s, want loaded (%v)", status, mgr.LoadError())
	}
	return mgr
}
