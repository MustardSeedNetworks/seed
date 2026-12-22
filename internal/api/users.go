// SPDX-License-Identifier: BUSL-1.1

package api

// users.go implements the Settings → Users CRUD surface added for seed#1191
// (multi_user). The endpoints are admin-only except for the self-password
// change path (operators and viewers may rotate their own password). Creating
// users is Pro-gated via requireFeature; all other operations are available on
// any tier so a Pro→Free downgrade doesn't render the existing users
// unmanageable.
//
// All user-store access goes through s.identityUsers (the use-case, ADR-0024).
// No raw s.persist references remain in this file.

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/roots/pkg/authlog"
	"github.com/MustardSeedNetworks/roots/pkg/credstore"

	"github.com/MustardSeedNetworks/seed/internal/auth"
	"github.com/MustardSeedNetworks/seed/internal/i18n"
	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
	"github.com/MustardSeedNetworks/seed/internal/identity/sso"
	"github.com/MustardSeedNetworks/seed/internal/identity/users"
	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// timeNow is package-internal indirection so tests can freeze the clock
// for LockedUntilFuture deterministically. Currently it just delegates
// to [time.Now]; the indirection unlocks future test fixtures.
func timeNow() time.Time { return time.Now() }

// errUserStoreUnavailable is the 503 for a user-store call made while the
// store has no database behind it.
func errUserStoreUnavailable() *apierr.Error {
	return errDBNotOpen("The user store is not available, so user accounts cannot be read or changed.")
}

// errUserNotFound is the 404 for a user name no account carries.
func errUserNotFound(target string) *apierr.Error {
	return apierr.New(apierr.NotFound, "No user named \""+target+"\" exists.",
		"Check the username in `Settings > Users`, then retry.").WithField("username")
}

// errAuthRequired is the 401 for a request that reached a handler with no
// authenticated user.
func errAuthRequired() *apierr.Error {
	return apierr.New(apierr.Unauthenticated, "Authentication is required for this action.",
		"Sign in, then retry.")
}

// errAdminRequired is the 403 for an action only an administrator may take.
func errAdminRequired(message string) *apierr.Error {
	return apierr.New(apierr.PermissionDenied, message,
		"Ask an administrator to make the change, or sign in as one.")
}

// errInvalidRole is the 400 for a role outside the three the product defines.
func errInvalidRole() *apierr.Error {
	return apierr.Invalid("role", "The role is not one of the roles seed defines.",
		"Use `admin`, `operator` or `viewer`.")
}

// UserResponse is the sanitized projection returned to the UI. The
// password hash, failed-attempts counter, and lock state are NEVER
// exposed (lock state is internal; the UI displays only Active /
// Disabled / Locked from the boolean lockedUntilFuture flag).
type UserResponse struct {
	ID           int64  `json:"id"`
	Username     string `json:"username"`
	Role         string `json:"role"`
	IsActive     bool   `json:"isActive"`
	AuthProvider string `json:"authProvider" jsonschema:"enum=local,enum=oidc"`
	// SSOIssuer and SSOSubject are the single sign-on identity the account
	// signs in with, when it has one.
	SSOIssuer         string `json:"ssoIssuer,omitempty"`
	SSOSubject        string `json:"ssoSubject,omitempty"`
	Email             string `json:"email,omitempty"`
	DisplayName       string `json:"displayName,omitempty"`
	LastLogin         string `json:"lastLogin,omitempty"`         // RFC3339 or empty
	LockedUntilFuture bool   `json:"lockedUntilFuture,omitempty"` // true iff a lock is currently in effect
	CreatedAt         string `json:"createdAt"`
	UpdatedAt         string `json:"updatedAt"`
}

// CreateUserRequest is the body of POST /api/v1/users.
type CreateUserRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
	Role     string `json:"role"`
}

// UpdateUserRequest is the body of PATCH /api/v1/users/{username}.
// All fields are optional; only the ones present are applied. Empty
// strings on Password/Role are treated as "leave unchanged".
type UpdateUserRequest struct {
	Password string `json:"password,omitempty"`
	// CurrentPassword is required when Password changes the caller's own
	// password: a session alone must not be enough to take the account.
	CurrentPassword string `json:"currentPassword,omitempty"`
	Role            string `json:"role,omitempty"`
	IsActive        *bool  `json:"isActive,omitempty"` // admin only: false deactivates, true reactivates
}

// handleUsers routes /api/v1/users (GET = list, POST = create).
func (s *Server) handleUsers(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.handleUsersList(w, r)
	case http.MethodPost:
		s.handleUserCreate(w, r)
	default:
		writeMethodNotAllowed(w, r)
	}
}

// handleUserByName routes /api/v1/users/{username} (GET, PATCH, DELETE).
func (s *Server) handleUserByName(w http.ResponseWriter, r *http.Request) {
	username := r.PathValue("username")
	switch r.Method {
	case http.MethodGet:
		s.handleUserGet(w, r, username)
	case http.MethodPatch:
		s.handleUserUpdate(w, r, username)
	case http.MethodDelete:
		s.handleUserDelete(w, r, username)
	default:
		writeMethodNotAllowed(w, r)
	}
}

// handleCurrentUser implements GET /api/v1/users/me — any authenticated
// caller can read their own record. Used by the UI to display the
// "you" badge on the Users list and to enforce client-side
// self-edit-only paths.
func (s *Server) handleCurrentUser(w http.ResponseWriter, r *http.Request) {
	caller := usernameFromContext(r)
	if caller == "" {
		writeErr(w, r, errAuthRequired())
		return
	}
	s.handleUserGet(w, r, caller)
}

func (s *Server) handleUsersList(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	list, err := s.identityUsers.List(r.Context())
	if err != nil {
		if errors.Is(err, users.ErrUnavailable) {
			writeErr(w, r, errUserStoreUnavailable())
			return
		}
		writeErr(w, r, internalErrMsg(r, err, "The user list could not be read from the user store."))
		return
	}
	resp := make([]UserResponse, 0, len(list))
	for _, u := range list {
		resp = append(resp, toUserResponse(u))
	}
	apierr.WriteJSON(w, r, logging.FromContext(r.Context()), http.StatusOK, resp)
}

func (s *Server) handleUserCreate(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	// Pro gate — Free + Starter are single-admin only.
	if !s.licenseAllowsMultiUser() {
		writeErr(w, r, apierr.New(apierr.Precondition, "Adding more than one user requires the Pro tier.",
			i18n.FromRequest(r).TWithData("errors.license.upgradeHint", map[string]any{"tier": "Pro"})))
		return
	}

	var req CreateUserRequest
	if !decodeJSONStrict(w, r, &req, MaxBodySizeJSON) {
		return
	}
	req.Username = strings.TrimSpace(req.Username)
	req.Role = strings.TrimSpace(req.Role)
	if req.Role == "" {
		req.Role = roles.Viewer
	}

	if err := credstore.ValidateUsername(req.Username); err != nil {
		writeErr(w, r, apierr.Invalid("username", "The username is not valid.", err.Error()+". Correct it and resend."))
		return
	}
	if !roles.IsValid(req.Role) {
		writeErr(w, r, errInvalidRole())
		return
	}
	if !s.enforcePassword(w, r, "user_create", req.Username, req.Password) {
		return
	}
	// Any new account is a grant of access (D-SEED-167).
	if !s.redeemStepUp(w, r) {
		return
	}

	hash, err := s.hashPassword(r.Context(), s.proxies.ClientIP(r), req.Password)
	if isHashBusy(err) {
		writeHashBusy(w, r)
		return
	}
	if err != nil {
		writeErr(w, r, internalErrMsg(r, err, "The password could not be hashed, so the account was not changed."))
		return
	}

	user, err := s.identityUsers.Create(r.Context(), req.Username, hash, req.Role)
	if err != nil {
		switch {
		case errors.Is(err, users.ErrUnavailable):
			writeErr(w, r, errUserStoreUnavailable())
		case errors.Is(err, users.ErrUserExists):
			writeErr(w, r, apierr.New(
				apierr.Conflict,
				"A user named \""+req.Username+"\" already exists.",
				"Choose a different username, or edit the existing account in `Settings > Users`.",
			).WithField("username"))
		default:
			writeErr(w, r, internalErrMsg(r, err, "The user could not be created in the user store."))
		}
		return
	}

	logging.FromContext(r.Context()).InfoContext(r.Context(), "user created",
		"actor", usernameFromContext(r), "target", user.Username, "role", user.Role,
		"event", "auth.user.created")
	s.recordAudit(r, "auth.user.created", auditResourceUser, user.Username, nil, toUserResponse(user))

	apierr.WriteJSON(w, r, logging.FromContext(r.Context()), http.StatusCreated, toUserResponse(user))
}

func (s *Server) handleUserGet(w http.ResponseWriter, r *http.Request, target string) {
	caller := usernameFromContext(r)
	if caller == "" {
		writeErr(w, r, errAuthRequired())
		return
	}
	// Self-read is always allowed; everyone else needs admin.
	if caller != target && !s.callerIsAdmin(r) {
		writeErr(w, r, errAdminRequired("Only an administrator can manage other users' accounts."))
		return
	}
	user, err := s.identityUsers.Get(r.Context(), target)
	if err != nil {
		switch {
		case errors.Is(err, users.ErrUnavailable):
			writeErr(w, r, errUserStoreUnavailable())
		case errors.Is(err, users.ErrUserNotFound):
			writeErr(w, r, errUserNotFound(target))
		default:
			writeErr(w, r, internalErrMsg(r, err, "The user could not be read from the user store."))
		}
		return
	}
	apierr.WriteJSON(w, r, logging.FromContext(r.Context()), http.StatusOK, toUserResponse(user))
}

func (s *Server) handleUserUpdate(w http.ResponseWriter, r *http.Request, target string) {
	caller := usernameFromContext(r)
	if caller == "" {
		writeErr(w, r, errAuthRequired())
		return
	}

	var req UpdateUserRequest
	if !decodeJSONStrict(w, r, &req, MaxBodySizeJSON) {
		return
	}
	if !s.checkUserUpdateAuthorization(w, r, caller, target, &req) {
		return
	}

	// Pre-check availability before any mutation so the 503 precedes
	// partial-update confusion when the store is nil.
	existing, checkErr := s.identityUsers.Get(r.Context(), target)
	if checkErr != nil {
		if errors.Is(checkErr, users.ErrUnavailable) {
			writeErr(w, r, errUserStoreUnavailable())
			return
		}
		// ErrUserNotFound and other errors propagate from the mutation helpers below.
	}
	// An account single sign-on created is admitted by its provider's groups
	// at every sign-in (msn-owner-decisions §33). A password would let it in
	// without them, and a role set here would be replaced at the next sign-in.
	if existing != nil && existing.AuthProvider == sso.AuthProviderOIDC && (req.Password != "" || req.Role != "") {
		writeErr(w, r, apierr.New(apierr.Conflict,
			"This account signs in through single sign-on, which sets its role.",
			"Change its groups at the identity provider, or link the identity to a local account instead."))
		return
	}

	if !s.authorizeAccountChange(w, r, target, &req) {
		return
	}
	applied, passwordChanged := s.applyUserUpdate(w, r, caller, target, &req)
	// A refused role change can follow a password change that already landed.
	if applied || passwordChanged {
		s.recordAccountAudit(r, "auth.user.updated", target, existing, passwordChanged)
	}
	if !applied {
		return
	}

	updated, err := s.identityUsers.Get(r.Context(), target)
	if err != nil {
		writeErr(
			w,
			r,
			internalErrMsg(r, err, "The account was updated but could not be read back from the user store."),
		)
		return
	}
	logging.FromContext(r.Context()).InfoContext(r.Context(), "user updated",
		"actor", caller, "target", target, "event", "auth.user.updated")
	apierr.WriteJSON(w, r, logging.FromContext(r.Context()), http.StatusOK, toUserResponse(updated))
}

// applyUserUpdate makes each change req asks for, in order, and answers the
// first one refused. It reports whether all were made, and whether the password
// was.
func (s *Server) applyUserUpdate(
	w http.ResponseWriter, r *http.Request, caller, target string, req *UpdateUserRequest,
) (bool, bool) {
	passwordChanged := false
	if req.Password != "" {
		if !s.applyPasswordUpdate(w, r, target, req.Password) {
			return false, false
		}
		passwordChanged = true
	}
	if req.Role != "" && !s.applyRoleUpdate(w, r, target, req.Role) {
		return false, passwordChanged
	}
	if req.IsActive != nil && !s.applyActive(w, r, caller, target, *req.IsActive) {
		return false, passwordChanged
	}
	return true, passwordChanged
}

// checkUserUpdateAuthorization enforces "self may only change own password,
// admin may do anything." Returns false (and writes the error response)
// when the caller may not proceed.
func (s *Server) checkUserUpdateAuthorization(
	w http.ResponseWriter, r *http.Request, caller, target string, req *UpdateUserRequest,
) bool {
	if caller != target && !s.callerIsAdmin(r) {
		writeErr(w, r, errAdminRequired("Only an administrator can manage other users' accounts."))
		return false
	}
	if caller == target && !s.callerIsAdmin(r) && (req.Role != "" || req.IsActive != nil) {
		writeErr(w, r, errAdminRequired(
			"Only an administrator can change a role or deactivate or reactivate an account."))
		return false
	}
	return true
}

// passwordSource labels a password update for the audit log: a user changing
// their own password versus an administrator resetting someone else's.
func passwordSource(r *http.Request, target string) string {
	if usernameFromContext(r) == target {
		return "user_change"
	}
	return "admin_reset"
}

// applyPasswordUpdate validates strength, hashes, and persists via the
// use-case; authorizeAccountChange has already checked the caller's proof.
// Returns false (and writes the error response) on any failure.
func (s *Server) applyPasswordUpdate(
	w http.ResponseWriter, r *http.Request, target, password string,
) bool {
	if !s.enforcePassword(w, r, passwordSource(r, target), target, password) {
		return false
	}
	hash, err := s.hashPassword(r.Context(), s.proxies.ClientIP(r), password)
	if isHashBusy(err) {
		writeHashBusy(w, r)
		return false
	}
	if err != nil {
		writeErr(w, r, internalErrMsg(r, err, "The password could not be hashed, so the account was not changed."))
		return false
	}
	if updErr := s.identityUsers.UpdatePassword(r.Context(), target, hash); updErr != nil {
		if errors.Is(updErr, users.ErrUserNotFound) {
			writeErr(w, r, errUserNotFound(target))
			return false
		}
		writeErr(w, r, internalErrMsg(r, updErr, "The new password could not be saved to the user store."))
		return false
	}
	// A recovery grant earned before this change must not overwrite it.
	s.passkeyGrants.Clear()
	s.keepCallerSignedIn(w, r, target)
	return true
}

func (s *Server) applyRoleUpdate(
	w http.ResponseWriter, r *http.Request, target, role string,
) bool {
	if !roles.IsValid(role) {
		writeErr(w, r, errInvalidRole())
		return false
	}
	err := s.identityUsers.UpdateRole(r.Context(), target, role)
	if err == nil {
		return true
	}
	switch {
	case errors.Is(err, users.ErrUserNotFound):
		writeErr(w, r, errUserNotFound(target))
	case errors.Is(err, users.ErrLastAdmin):
		writeErr(
			w,
			r,
			apierr.New(apierr.Conflict, "The last administrator cannot be demoted, or seed would have no one able to manage it.",
				"Promote another user to `admin` first, then change this role.").
				WithField("role"),
		)
	default:
		writeErr(w, r, internalErrMsg(r, err, "The new role could not be saved to the user store."))
	}
	return false
}

// applyActive deactivates or reactivates target. The caller is already known
// to be an admin (checkUserUpdateAuthorization). Deactivating your own
// account is refused, so an admin cannot lock themselves out mid-session.
func (s *Server) applyActive(
	w http.ResponseWriter, r *http.Request, caller, target string, active bool,
) bool {
	if !active && caller == target {
		writeErr(w, r, apierr.New(apierr.Conflict, "You cannot deactivate the account you are signed in with.",
			"Ask another administrator to deactivate it.").WithField("isActive"))
		return false
	}
	err := s.identityUsers.SetActive(r.Context(), target, active)
	if err == nil {
		return true
	}
	if errors.Is(err, users.ErrUserNotFound) {
		writeErr(w, r, errUserNotFound(target))
		return false
	}
	writeErr(w, r, internalErrMsg(r, err, "The account's active state could not be saved to the user store."))
	return false
}

func (s *Server) handleUserDelete(w http.ResponseWriter, r *http.Request, target string) {
	if !s.requireAdmin(w, r) {
		return
	}
	caller := usernameFromContext(r)
	if caller == target {
		writeErr(w, r, apierr.New(apierr.Conflict, "You cannot delete the account you are signed in with.",
			"Ask another administrator to delete it."))
		return
	}
	if !s.redeemStepUp(w, r) {
		return
	}
	var before any
	if existing, err := s.identityUsers.Get(r.Context(), target); err == nil {
		before = toUserResponse(existing)
	}
	if err := s.identityUsers.Delete(r.Context(), target); err != nil {
		switch {
		case errors.Is(err, users.ErrUnavailable):
			writeErr(w, r, errUserStoreUnavailable())
		case errors.Is(err, users.ErrUserNotFound):
			writeErr(w, r, errUserNotFound(target))
		case errors.Is(err, users.ErrLastAdmin):
			writeErr(
				w,
				r,
				apierr.New(
					apierr.Conflict,
					"The last administrator cannot be deleted, or seed would have no one able to manage it.",
					"Promote another user to `admin` first, then delete this account.",
				),
			)
		default:
			writeErr(w, r, internalErrMsg(r, err, "The account could not be deleted from the user store."))
		}
		return
	}
	logging.FromContext(r.Context()).InfoContext(r.Context(), "user deleted",
		"actor", caller, "target", target, "event", "auth.user.deleted")
	s.recordAudit(r, "auth.user.deleted", auditResourceUser, target, before, nil)
	w.WriteHeader(http.StatusNoContent)
}

// requireAdmin replies 403 (or 401 if no caller) when the requester is
// not an admin. Returns true only if the request may proceed.
func (s *Server) requireAdmin(w http.ResponseWriter, r *http.Request) bool {
	caller := usernameFromContext(r)
	if caller == "" {
		writeErr(w, r, errAuthRequired())
		return false
	}
	if !s.callerIsAdmin(r) {
		writeErr(w, r, errAdminRequired("Only an administrator can manage other users' accounts."))
		return false
	}
	return true
}

// callerRole resolves the requesting user's role. ok is false when the
// role can't be established (no caller, lookup failure, inactive user).
// When no user DB is configured (single-user/env mode) it returns
// admin/true: the lone env-configured operator is implicitly admin, which
// keeps single-user dev builds fully usable.
//
// The user lookup goes through the identityUsers use-case (ADR-0024):
// users.ErrUnavailable maps to the existing "no DB = admin" dev tolerance;
// all other errors (not-found, inactive) return ("", false).
func (s *Server) callerRole(r *http.Request) (string, bool) {
	caller := usernameFromContext(r)
	// No user use-case wired = no multi-user authorization model in effect
	// (the use-case is always wired in production via initUseCases; this only
	// fires in bare-server unit tests), so the gate has nothing to enforce —
	// treat the request as admin. This preserves the long-standing
	// callerIsAdmin "no user store = admin" tolerance from the pre-strangle
	// `s.persist == nil` branch.
	if s.identityUsers == nil {
		return roles.Admin, true
	}
	// Production single-user still gets an identity from the auth middleware,
	// so a wired use-case with a nil underlying store (ErrUnavailable) keeps
	// the same admin tolerance.
	u, err := s.identityUsers.Get(r.Context(), caller)
	if errors.Is(err, users.ErrUnavailable) {
		return roles.Admin, true
	}
	if caller == "" {
		return "", false
	}
	if err != nil || !u.IsActive {
		return "", false
	}
	// #1255: PAT auth records a per-token role cap on the context. The
	// effective role becomes the lower of the owner's role and the
	// token's scope so an automation token minted from an admin owner
	// can't escalate. An invalid/unknown scope value is ignored (rank-0
	// would lock the token out entirely, the wrong failure mode for a
	// malformed value).
	if scope := auth.TokenScopeFromContext(r.Context()); scope != "" && roles.IsValid(scope) {
		if roleRank(scope) < roleRank(u.Role) {
			return scope, true
		}
	}
	return u.Role, true
}

// Role ranks order the three roles for >= comparisons. Unknown/unresolved
// roles rank at rankNone so they never satisfy a minimum of viewer or above.
const (
	rankNone     = 0
	rankViewer   = 1
	rankOperator = 2
	rankAdmin    = 3
)

// roleRank maps a role string to its comparable rank.
func roleRank(role string) int {
	switch role {
	case roles.Admin:
		return rankAdmin
	case roles.Operator:
		return rankOperator
	case roles.Viewer:
		return rankViewer
	default:
		return rankNone
	}
}

// callerIsAdmin reports whether the request's user is an admin. Tolerates
// a missing DB (dev builds) by assuming admin so the panel stays usable.
func (s *Server) callerIsAdmin(r *http.Request) bool {
	role, ok := s.callerRole(r)
	return ok && role == roles.Admin
}

// requireRole replies 401 (no caller) or 403 (under-privileged) unless the
// requester's role ranks at or above min. Returns true when the request
// may proceed.
//
// Denials emit roots' authlog `event=auth.forbidden` record (#1257) so SIEM
// pipelines across the fleet filter authorization failures uniformly:
// reason=credentials for a caller with no session, reason=role for one whose
// role is too low (niac's is reason=scope), so one rule matches all of them
// and a detection can still split on mechanism.
func (s *Server) requireRole(w http.ResponseWriter, r *http.Request, minRole string) bool {
	role, ok := s.callerRole(r)
	if !ok {
		authlog.Forbidden(r.Context(), logging.FromContext(r.Context()).With("required_role", minRole), r,
			authlog.ReasonCredentials, s.proxies.ClientIP(r), "")
		writeErr(w, r, errAuthRequired())
		return false
	}
	if roleRank(role) < roleRank(minRole) {
		// authlog fixes the fleet record (event=auth.forbidden, reason, client
		// IP, path, method, username); the roles ride along as extra attributes.
		authlog.Forbidden(r.Context(),
			logging.FromContext(r.Context()).With("required_role", minRole, "actual_role", role),
			r, authlog.ReasonRole, s.proxies.ClientIP(r), usernameFromContext(r))
		writeErr(w, r, errAdminRequired("This action requires the "+minRole+" role."))
		return false
	}
	return true
}

// writeGated wraps a handler so that state-changing methods require minRole
// or above while safe reads (GET/HEAD/OPTIONS) pass through untouched.
// Applied at route registration to persistent-configuration endpoints so
// viewers stay read-only on them; diagnostic actions (scans/pings/traceroute)
// are deliberately left ungated (#1226).
func (s *Server) writeGated(minRole string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			next(w, r)
		default:
			if !s.requireRole(w, r, minRole) {
				return
			}
			next(w, r)
		}
	}
}

// licenseAllowsMultiUser reports whether the active license tier may
// add users beyond the bootstrap admin. Pro grants it; trial Pro
// grants it; Free + Starter do not. A nil license manager is treated
// as "license disabled" (dev / test) and permits.
func (s *Server) licenseAllowsMultiUser() bool {
	mgr := s.licenseManager()
	if mgr == nil {
		return true
	}
	return mgr.HasFeature("multi_user")
}

func toUserResponse(u *users.User) UserResponse {
	out := UserResponse{
		ID:           u.ID,
		Username:     u.Username,
		Role:         u.Role,
		IsActive:     u.IsActive,
		AuthProvider: u.AuthProvider,
		SSOIssuer:    u.OIDCIssuer,
		SSOSubject:   u.ExternalID,
		Email:        u.Email,
		DisplayName:  u.DisplayName,
		CreatedAt:    u.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"),
		UpdatedAt:    u.UpdatedAt.UTC().Format("2006-01-02T15:04:05Z"),
	}
	if u.LastLogin != nil && !u.LastLogin.IsZero() {
		out.LastLogin = u.LastLogin.UTC().Format("2006-01-02T15:04:05Z")
	}
	if u.LockedUntil != nil && u.LockedUntil.After(timeNow()) {
		out.LockedUntilFuture = true
	}
	return out
}
