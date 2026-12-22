package checkers

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
)

// maxRedirects is the net/http client's own limit.
const maxRedirects = 10

var errRedirects = fmt.Errorf("stopped after %d redirects", maxRedirects)

// SecretOpener returns the plaintext of a stored credential.
type SecretOpener func(stored string) (string, error)

// SignIn is how a check signs in. The credentials are sealed.
type SignIn struct {
	AuthType    string `json:"auth_type,omitempty"`    // none|basic|bearer, default none
	Username    string `json:"username,omitempty"`     // required for basic
	Password    string `json:"password,omitempty"`     // used with basic
	BearerToken string `json:"bearer_token,omitempty"` // required for bearer
}

// apply sets the Authorization header s asks for. The credentials are opened
// here, so they are in the clear for no longer than the request.
func (s SignIn) apply(req *http.Request, open SecretOpener) error {
	switch strings.ToLower(s.AuthType) {
	case "", "none":
		return nil

	case "basic":
		if s.Username == "" {
			return errors.New("no user name and password are set for this check")
		}
		username, err := open(s.Username)
		if err != nil {
			return err
		}
		password, err := open(s.Password)
		if err != nil {
			return err
		}
		req.SetBasicAuth(username, password)

	case "bearer":
		if s.BearerToken == "" {
			return errors.New("no bearer token is set for this check")
		}
		token, err := open(s.BearerToken)
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+token)

	default:
		return fmt.Errorf("unknown auth type: %s", s.AuthType)
	}

	return nil
}

// followRedirect follows a redirect as the default client does, but takes the
// credentials only to the server they were entered for.
func followRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= maxRedirects {
		return errRedirects
	}
	if first := via[0].URL; req.URL.Scheme != first.Scheme || req.URL.Host != first.Host {
		req.Header.Del("Authorization")
	}
	return nil
}
