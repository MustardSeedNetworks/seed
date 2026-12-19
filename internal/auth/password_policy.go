// password_policy.go is the one password-set policy for package auth.
//
// CheckPassword is the chokepoint every handler that stores a password calls:
// setup, recovery, user create, self change and admin reset. The rules are
// roots' passwordpolicy (length, upper byte bound, zxcvbn score floor);
// seed only decides whether the breach lookup runs, which it does solely when
// the operator opts in with SEED_ENABLE_HIBP=1.

package auth

import (
	"context"
	"fmt"
	"os"

	"github.com/MustardSeedNetworks/roots/pkg/passwordpolicy"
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
// built from. setupComplete gates the opted-in breach lookup: nothing calls out
// before first-run setup, so the first administrator password gets the local
// checks only. A rejection is a *passwordpolicy.Rejection; callers translate it.
func CheckPassword(
	ctx context.Context, candidate string, userInputs []string, setupComplete func() (bool, error),
) (passwordpolicy.Result, error) {
	policy, err := policyContext(userInputs, setupComplete)
	if err != nil {
		return passwordpolicy.Result{}, err
	}
	return passwordpolicy.Check(ctx, candidate, policy)
}

// policyContext carries the HIBP client only when the operator opted in;
// without it passwordpolicy skips the lookup and stays offline. A failed
// lookup never rejects: passwordpolicy records it as not checked.
func policyContext(userInputs []string, setupComplete func() (bool, error)) (passwordpolicy.Context, error) {
	policy := passwordpolicy.Context{UserInputs: userInputs, Breach: nil}
	if os.Getenv(hibpEnvEnable) != "1" {
		return policy, nil
	}
	hibp, err := passwordpolicy.NewHIBP(hibpUserAgent, setupComplete)
	if err != nil {
		return passwordpolicy.Context{}, fmt.Errorf("breach lookup: %w", err)
	}
	policy.Breach = hibp
	return policy, nil
}
