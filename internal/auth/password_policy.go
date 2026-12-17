// password_policy.go is the one password-set policy for package auth.
//
// CheckPassword is the chokepoint every handler that stores a password calls:
// setup, recovery, user create, self change and admin reset. The rules are
// foundation's passwordpolicy (length, upper byte bound, zxcvbn score floor);
// seed only decides whether the breach lookup runs, which it does solely when
// the operator opts in with SEED_ENABLE_HIBP=1.

package auth

import (
	"context"
	"os"

	"github.com/MustardSeedNetworks/foundation/pkg/passwordpolicy"
)

const (
	// hibpEnvEnable is the operator opt-in: any value but exactly "1" keeps
	// the check offline.
	hibpEnvEnable = "SEED_ENABLE_HIBP"
	// hibpUserAgent identifies seed to the HIBP API, which its terms require.
	hibpUserAgent = "seed/security-check"
)

// CheckPassword applies the fleet password policy to candidate. userInputs are
// the identity strings (username, email, display name) a password must not be
// built from. A rejection is a *passwordpolicy.Rejection; callers translate it.
func CheckPassword(ctx context.Context, candidate string, userInputs []string) (passwordpolicy.Result, error) {
	return passwordpolicy.Check(ctx, candidate, passwordpolicy.Context{
		UserInputs: userInputs,
		Breach:     breachChecker(),
	})
}

// breachChecker returns the HIBP client when the operator opted in, and nil
// otherwise, which makes passwordpolicy skip the lookup and stay offline. A
// failed lookup never rejects: passwordpolicy records it as not checked.
func breachChecker() passwordpolicy.BreachChecker {
	if os.Getenv(hibpEnvEnable) != "1" {
		return nil
	}
	return passwordpolicy.NewHIBP(hibpUserAgent)
}
