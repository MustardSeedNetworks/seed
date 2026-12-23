// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/identity/users"
)

// A deactivated user is refused at the door, with the same 401 as a wrong
// password, and cannot start a passkey sign-in either. Before, the password
// check ignored is_active and the login answered 200 with a session.
func TestDeactivatedUserCannotSignIn(t *testing.T) {
	s, db := stepUpServer(t)
	if _, err := db.ChangeUser(t.Context(), "oper", users.Change{Active: new(false)}); err != nil {
		t.Fatal(err)
	}

	body, err := json.Marshal(LoginRequest{Username: "oper", Password: stepUpPassword})
	if err != nil {
		t.Fatal(err)
	}
	w := serveRouted(s, httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(body)))
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("login as a deactivated user = %d, want 401: %s", w.Code, w.Body)
	}

	if _, _, err = s.loadPasskeyUser(t.Context(), "oper"); !errors.Is(err, users.ErrUserInactive) {
		t.Fatalf("loadPasskeyUser of a deactivated user: err = %v, want ErrUserInactive", err)
	}
}
