// SPDX-License-Identifier: BUSL-1.1

package api

// sso_idp_internal_test.go is an in-process OpenID Connect provider for the
// single sign-on tests: discovery, JWKS and a token endpoint that checks the
// PKCE verifier and signs an RS256 ID token. There is no authorization page;
// a test reads the redirect Seed sends the browser to and issues the code the
// page would have.

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	testIDPClientID = "seed-client"
	testIDPSecret   = "seed-secret"
	testIDPKeyID    = "k1"
)

type testIDPGrant struct {
	nonce, challenge, subject string
	groups                    []string
	authTime                  time.Time // zero leaves auth_time out
}

type testIDP struct {
	srv   *httptest.Server
	key   *rsa.PrivateKey
	mu    sync.Mutex
	codes map[string]testIDPGrant
}

func newTestIDP(t *testing.T) *testIDP {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("rsa key: %v", err)
	}
	idp := &testIDP{key: key, codes: map[string]testIDPGrant{}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		writeTestJSON(w, map[string]any{
			"issuer":                                idp.issuer(),
			"authorization_endpoint":                idp.issuer() + "authorize",
			"token_endpoint":                        idp.issuer() + "token",
			"jwks_uri":                              idp.issuer() + "jwks",
			"id_token_signing_alg_values_supported": []string{"RS256"},
			"code_challenge_methods_supported":      []string{"S256"},
		})
	})
	mux.HandleFunc("GET /jwks", func(w http.ResponseWriter, _ *http.Request) {
		writeTestJSON(w, map[string]any{"keys": []map[string]string{{
			"kty": "RSA", "kid": testIDPKeyID, "alg": "RS256", "use": "sig",
			"n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
			"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes()),
		}}})
	})
	mux.HandleFunc("POST /token", idp.token)
	idp.srv = httptest.NewTLSServer(mux)
	t.Cleanup(idp.srv.Close)
	return idp
}

func (idp *testIDP) issuer() string { return idp.srv.URL + "/" }

// issueCode stands in for the authorization page: it reads the nonce and PKCE
// challenge from the URL Seed redirected to and returns a code for subject.
func (idp *testIDP) issueCode(t *testing.T, authURL *url.URL, subject string, groups []string) string {
	t.Helper()
	return idp.issueCodeAt(t, authURL, subject, groups, time.Time{})
}

// issueCodeAt is issueCode for a token that says the user authenticated at
// authTime.
func (idp *testIDP) issueCodeAt(
	t *testing.T, authURL *url.URL, subject string, groups []string, authTime time.Time,
) string {
	t.Helper()
	q := authURL.Query()
	if q.Get("code_challenge_method") != "S256" || q.Get("client_id") != testIDPClientID {
		t.Fatalf("authorization request is missing PKCE or the client: %s", authURL)
	}
	code := rand.Text()
	idp.mu.Lock()
	idp.codes[code] = testIDPGrant{
		nonce:     q.Get("nonce"),
		challenge: q.Get("code_challenge"),
		subject:   subject,
		groups:    groups,
		authTime:  authTime,
	}
	idp.mu.Unlock()
	return code
}

func (idp *testIDP) token(w http.ResponseWriter, r *http.Request) {
	user, pass, ok := r.BasicAuth()
	if !ok || user != testIDPClientID || pass != testIDPSecret || r.ParseForm() != nil {
		http.Error(w, `{"error":"invalid_client"}`, http.StatusUnauthorized)
		return
	}
	idp.mu.Lock()
	grant, found := idp.codes[r.PostForm.Get("code")]
	delete(idp.codes, r.PostForm.Get("code"))
	idp.mu.Unlock()
	sum := sha256.Sum256([]byte(r.PostForm.Get("code_verifier")))
	if !found || base64.RawURLEncoding.EncodeToString(sum[:]) != grant.challenge {
		http.Error(w, `{"error":"invalid_grant"}`, http.StatusBadRequest)
		return
	}
	now := time.Now()
	claims := jwt.MapClaims{
		"iss": idp.issuer(), "aud": testIDPClientID, "sub": grant.subject, "nonce": grant.nonce,
		"iat": now.Unix(), "exp": now.Add(5 * time.Minute).Unix(),
		"email": grant.subject + "@example.test", "name": "Test " + grant.subject, "groups": grant.groups,
	}
	if !grant.authTime.IsZero() {
		claims["auth_time"] = grant.authTime.Unix()
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	tok.Header["kid"] = testIDPKeyID
	signed, err := tok.SignedString(idp.key)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeTestJSON(w, map[string]any{"access_token": "at", "token_type": "Bearer", "id_token": signed})
}

func writeTestJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
