// totp_test.go — unit tests for the TOTP MFA helpers.
package auth_test

import (
	"strings"
	"testing"
	"time"

	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	fndtotp "github.com/MustardSeedNetworks/foundation/pkg/totp"

	"github.com/MustardSeedNetworks/seed/internal/auth"
)

// codeAt computes the TOTP code that pquerna/otp would derive for the
// given secret at the given time. We use this in the tests rather than
// hard-coding codes so the tests stay deterministic across time zones
// and clock skews on CI runners.
func codeAt(t *testing.T, secret string, at time.Time) string {
	t.Helper()
	code, err := totp.GenerateCodeCustom(secret, at, totp.ValidateOpts{
		Period:    30,
		Digits:    otp.DigitsSix,
		Algorithm: otp.AlgorithmSHA1,
	})
	require.NoError(t, err)
	return code
}

// TestGenerateTOTPSecret_RoundTrip verifies that a freshly generated
// secret can be used to derive a code that foundation's verifier accepts.
func TestGenerateTOTPSecret_RoundTrip(t *testing.T) {
	setup, err := auth.GenerateTOTPSecret("alice@example.com", "")
	require.NoError(t, err)
	require.NotNil(t, setup)
	assert.NotEmpty(t, setup.Secret, "secret should be non-empty")
	assert.True(
		t,
		strings.HasPrefix(setup.ProvisioningURI, "otpauth://"),
		"expected otpauth:// URI, got %q", setup.ProvisioningURI,
	)
	// Issuer defaults to "Seed" — case-sensitive substring check is
	// enough since the URI is URL-encoded.
	assert.Contains(t, setup.ProvisioningURI, "Seed")
	assert.NotEmpty(t, setup.QRCodePNG, "QR code PNG must be non-empty")
	// PNG magic bytes — sanity check we didn't return a stub.
	assert.Equal(t,
		[]byte{0x89, 0x50, 0x4e, 0x47}, setup.QRCodePNG[:4],
		"QR code must start with PNG magic bytes")

	now := time.Now()
	code := codeAt(t, setup.Secret, now)
	require.NoError(t, fndtotp.NewVerifier(func() time.Time { return now }).Verify(setup.Secret, code),
		"freshly derived code must verify")
}
