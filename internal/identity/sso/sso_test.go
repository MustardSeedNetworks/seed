package sso_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
	"github.com/MustardSeedNetworks/seed/internal/identity/sso"
	"github.com/MustardSeedNetworks/seed/internal/identity/users"
)

const (
	issuerA = "https://auth.example.test/application/o/seed/"
	issuerB = "https://login.example.test/tenant/v2.0"
)

type identityKey struct{ issuer, subject string }

// memRepo is an in-memory sso.Repository keyed the way the database is.
type memRepo struct {
	byName   map[string]*users.User
	byID     map[identityKey]string
	versions map[string]int
	down     bool
}

func newMemRepo(seed ...*users.User) *memRepo {
	r := &memRepo{byName: map[string]*users.User{}, byID: map[identityKey]string{}, versions: map[string]int{}}
	for _, u := range seed {
		r.byName[u.Username] = u
		if u.OIDCIssuer != "" {
			r.byID[identityKey{u.OIDCIssuer, u.ExternalID}] = u.Username
		}
	}
	return r
}

func (r *memRepo) Available() bool { return !r.down }

func (r *memRepo) FindByIdentity(_ context.Context, issuer, subject string) (*users.User, error) {
	name, ok := r.byID[identityKey{issuer, subject}]
	if !ok {
		return nil, users.ErrUserNotFound
	}
	u := *r.byName[name]
	return &u, nil
}

func (r *memRepo) CreateOIDCUser(_ context.Context, username, role string, in sso.Identity) (*users.User, error) {
	if _, taken := r.byID[identityKey{in.Issuer, in.Subject}]; taken {
		return nil, sso.ErrIdentityTaken
	}
	u := &users.User{
		Username: username, Role: role, IsActive: true, AuthProvider: sso.AuthProviderOIDC,
		OIDCIssuer: in.Issuer, ExternalID: in.Subject, Email: in.Email, DisplayName: in.DisplayName,
	}
	r.byName[username] = u
	r.byID[identityKey{in.Issuer, in.Subject}] = username
	return u, nil
}

func (r *memRepo) RefreshProfile(_ context.Context, username, email, displayName string) error {
	r.byName[username].Email, r.byName[username].DisplayName = email, displayName
	return nil
}

func (r *memRepo) UpdateUserRole(_ context.Context, username, role string) error {
	if r.byName[username].Role == roles.Admin && role != roles.Admin {
		admins := 0
		for _, u := range r.byName {
			if u.Role == roles.Admin && u.IsActive {
				admins++
			}
		}
		if admins <= 1 {
			return users.ErrLastAdmin
		}
	}
	r.byName[username].Role = role
	return nil
}

func (r *memRepo) IncrementTokenVersion(_ context.Context, username string) error {
	r.versions[username]++
	return nil
}

func (r *memRepo) EndIssuerSessions(_ context.Context, issuer string) (int64, error) {
	var n int64
	for _, u := range r.byName {
		if u.AuthProvider == sso.AuthProviderOIDC && u.OIDCIssuer == issuer {
			r.versions[u.Username]++
			n++
		}
	}
	return n, nil
}

func (r *memRepo) LinkIdentity(_ context.Context, username, issuer, subject string) error {
	u, ok := r.byName[username]
	if !ok {
		return users.ErrUserNotFound
	}
	if holder, taken := r.byID[identityKey{issuer, subject}]; taken && holder != username {
		return sso.ErrIdentityTaken
	}
	u.OIDCIssuer, u.ExternalID = issuer, subject
	r.byID[identityKey{issuer, subject}] = username
	return nil
}

func (r *memRepo) UnlinkIdentity(_ context.Context, username string) error {
	u, ok := r.byName[username]
	if !ok {
		return users.ErrUserNotFound
	}
	delete(r.byID, identityKey{u.OIDCIssuer, u.ExternalID})
	u.OIDCIssuer, u.ExternalID = "", ""
	return nil
}

func testMapping() []sso.Mapping {
	return []sso.Mapping{
		{Group: "seed-viewers", Role: roles.Viewer},
		{Group: "seed-operators", Role: roles.Operator},
		{Group: "seed-admins", Role: roles.Admin},
	}
}

func localAdmin(name string) *users.User {
	return &users.User{Username: name, Role: roles.Admin, IsActive: true, AuthProvider: "local"}
}

func TestAdmit(t *testing.T) {
	createdOperator := &users.User{
		Username: sso.Username(issuerA, "sub-1"), Role: roles.Operator, IsActive: true,
		AuthProvider: sso.AuthProviderOIDC, OIDCIssuer: issuerA, ExternalID: "sub-1",
	}
	linkedLocal := &users.User{
		Username: "kris", Role: roles.Admin, IsActive: true, AuthProvider: "local",
		OIDCIssuer: issuerA, ExternalID: "sub-linked",
	}
	disabled := &users.User{
		Username: sso.Username(issuerA, "sub-off"), Role: roles.Viewer, IsActive: false,
		AuthProvider: sso.AuthProviderOIDC, OIDCIssuer: issuerA, ExternalID: "sub-off",
	}
	lastAdmin := &users.User{
		Username: sso.Username(issuerA, "sub-admin"), Role: roles.Admin, IsActive: true,
		AuthProvider: sso.AuthProviderOIDC, OIDCIssuer: issuerA, ExternalID: "sub-admin",
	}

	for _, tc := range []struct {
		name         string
		seed         []*users.User
		in           sso.Identity
		wantErr      error
		wantRole     string
		wantUser     string
		wantSessions bool // the account's sessions were ended
	}{
		{
			name:    "new identity, no group maps: refused, nothing created",
			in:      sso.Identity{Issuer: issuerA, Subject: "sub-new", Groups: []string{"staff"}},
			wantErr: sso.ErrNotAdmitted,
		},
		{
			name:     "new identity, mapped group: created with that role",
			in:       sso.Identity{Issuer: issuerA, Subject: "sub-new", Groups: []string{"seed-operators"}},
			wantRole: roles.Operator,
			wantUser: sso.Username(issuerA, "sub-new"),
		},
		{
			name:     "several groups map: the highest role wins",
			in:       sso.Identity{Issuer: issuerA, Subject: "sub-new", Groups: []string{"seed-viewers", "seed-admins"}},
			wantRole: roles.Admin,
			wantUser: sso.Username(issuerA, "sub-new"),
		},
		{
			name:     "created account, groups now map higher: role follows",
			seed:     []*users.User{localAdmin("admin"), createdOperator},
			in:       sso.Identity{Issuer: issuerA, Subject: "sub-1", Groups: []string{"seed-admins"}},
			wantRole: roles.Admin,
			wantUser: createdOperator.Username,
		},
		{
			name:     "created account, groups now map lower: demoted",
			seed:     []*users.User{localAdmin("admin"), createdOperator},
			in:       sso.Identity{Issuer: issuerA, Subject: "sub-1", Groups: []string{"seed-viewers"}},
			wantRole: roles.Viewer,
			wantUser: createdOperator.Username,
		},
		{
			name:         "created account, no group maps any more: refused, sessions ended",
			seed:         []*users.User{localAdmin("admin"), createdOperator},
			in:           sso.Identity{Issuer: issuerA, Subject: "sub-1", Groups: nil},
			wantErr:      sso.ErrNotAdmitted,
			wantUser:     createdOperator.Username,
			wantSessions: true,
		},
		{
			name:     "linked local account keeps its own role whatever the groups",
			seed:     []*users.User{linkedLocal},
			in:       sso.Identity{Issuer: issuerA, Subject: "sub-linked", Groups: []string{"seed-viewers"}},
			wantRole: roles.Admin,
			wantUser: "kris",
		},
		{
			name:     "linked local account needs no mapped group",
			seed:     []*users.User{linkedLocal},
			in:       sso.Identity{Issuer: issuerA, Subject: "sub-linked"},
			wantRole: roles.Admin,
			wantUser: "kris",
		},
		{
			name:    "disabled account is refused even with a mapped group",
			seed:    []*users.User{disabled},
			in:      sso.Identity{Issuer: issuerA, Subject: "sub-off", Groups: []string{"seed-admins"}},
			wantErr: sso.ErrDisabled,
		},
		{
			name:    "the last admin is not demoted by a group change",
			seed:    []*users.User{lastAdmin},
			in:      sso.Identity{Issuer: issuerA, Subject: "sub-admin", Groups: []string{"seed-viewers"}},
			wantErr: users.ErrLastAdmin,
		},
		{
			name:     "same subject under another issuer is another identity",
			seed:     []*users.User{linkedLocal},
			in:       sso.Identity{Issuer: issuerB, Subject: "sub-linked", Groups: []string{"seed-viewers"}},
			wantRole: roles.Viewer,
			wantUser: sso.Username(issuerB, "sub-linked"),
		},
		{
			name: "an email matching a local account is never used to match",
			seed: []*users.User{{
				Username: "kris", Role: roles.Admin, IsActive: true, AuthProvider: "local", Email: "kris@example.test",
			}},
			in:      sso.Identity{Issuer: issuerA, Subject: "sub-x", Email: "kris@example.test"},
			wantErr: sso.ErrNotAdmitted,
		},
		{
			name:    "identity without a subject is refused",
			in:      sso.Identity{Issuer: issuerA, Groups: []string{"seed-admins"}},
			wantErr: sso.ErrIncomplete,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := newMemRepo(tc.seed...)
			got, err := sso.NewService(repo).Admit(t.Context(), tc.in, testMapping())
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				require.Nil(t, got)
				require.Equal(t, tc.wantSessions, repo.versions[tc.wantUser] > 0)
				if errors.Is(tc.wantErr, sso.ErrNotAdmitted) && !tc.wantSessions {
					_, created := repo.byID[identityKey{tc.in.Issuer, tc.in.Subject}]
					require.False(t, created, "a refused sign-in must not create an account")
				}
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.wantUser, got.Username)
			require.Equal(t, tc.wantRole, got.Role)
			require.Equal(t, tc.wantRole, repo.byName[tc.wantUser].Role, "the stored role must match")
		})
	}
}

func TestAdmitRefreshesProfile(t *testing.T) {
	repo := newMemRepo(&users.User{
		Username: "kris", Role: roles.Admin, IsActive: true, AuthProvider: "local",
		OIDCIssuer: issuerA, ExternalID: "sub-linked", Email: "old@example.test",
	})
	got, err := sso.NewService(repo).Admit(t.Context(),
		sso.Identity{Issuer: issuerA, Subject: "sub-linked", Email: "new@example.test", DisplayName: "Kris"}, nil)
	require.NoError(t, err)
	require.Equal(t, "new@example.test", got.Email)
	require.Equal(t, "Kris", repo.byName["kris"].DisplayName)
}

func TestLinkAndUnlink(t *testing.T) {
	repo := newMemRepo(localAdmin("kris"), localAdmin("ops"))
	svc := sso.NewService(repo)

	require.NoError(t, svc.Link(t.Context(), "kris", issuerA, "sub-1"))
	require.ErrorIs(t, svc.Link(t.Context(), "ops", issuerA, "sub-1"), sso.ErrIdentityTaken)
	require.ErrorIs(t, svc.Link(t.Context(), "nobody", issuerA, "sub-2"), users.ErrUserNotFound)
	require.ErrorIs(t, svc.Link(t.Context(), "ops", issuerA, ""), sso.ErrIncomplete)

	got, err := svc.Admit(t.Context(), sso.Identity{Issuer: issuerA, Subject: "sub-1"}, nil)
	require.NoError(t, err)
	require.Equal(t, "kris", got.Username)

	require.NoError(t, svc.Unlink(t.Context(), "kris"))
	require.Equal(t, 1, repo.versions["kris"], "unlinking ends the account's sessions")
	_, err = svc.Admit(t.Context(), sso.Identity{Issuer: issuerA, Subject: "sub-1"}, nil)
	require.ErrorIs(t, err, sso.ErrNotAdmitted)
}

func TestUnavailable(t *testing.T) {
	repo := newMemRepo()
	repo.down = true
	svc := sso.NewService(repo)
	_, err := svc.Admit(t.Context(), sso.Identity{Issuer: issuerA, Subject: "s"}, testMapping())
	require.ErrorIs(t, err, sso.ErrUnavailable)
	require.ErrorIs(t, svc.Link(t.Context(), "kris", issuerA, "s"), sso.ErrUnavailable)
	require.ErrorIs(t, svc.Unlink(t.Context(), "kris"), sso.ErrUnavailable)
}

func TestUsername(t *testing.T) {
	a := sso.Username(issuerA, "sub")
	require.Len(t, a, len("oidc-")+32)
	require.Equal(t, a, sso.Username(issuerA, "sub"), "stable for one identity")
	require.NotEqual(t, a, sso.Username(issuerB, "sub"))
	require.NotEqual(t, sso.Username("ab", "c"), sso.Username("a", "bc"), "the separator keeps fields apart")
}

func TestMappedRoleIgnoresUnknownRoles(t *testing.T) {
	require.Empty(t, sso.MappedRole([]string{"g"}, []sso.Mapping{{Group: "g", Role: "root"}}))
	require.Equal(t, roles.Viewer, sso.MappedRole([]string{"g"}, []sso.Mapping{
		{Group: "g", Role: "root"}, {Group: "g", Role: roles.Viewer},
	}))
}

func TestEndSessions(t *testing.T) {
	repo := newMemRepo(localAdmin("kris"))
	svc := sso.NewService(repo)
	for _, sub := range []string{"a", "b"} {
		_, err := svc.Admit(t.Context(), sso.Identity{Issuer: issuerA, Subject: sub, Groups: []string{"seed-viewers"}},
			testMapping())
		require.NoError(t, err)
	}
	_, err := svc.Admit(t.Context(), sso.Identity{Issuer: issuerB, Subject: "c", Groups: []string{"seed-viewers"}},
		testMapping())
	require.NoError(t, err)
	require.NoError(t, svc.Link(t.Context(), "kris", issuerA, "k"))

	n, err := svc.EndSessions(t.Context(), issuerA)
	require.NoError(t, err)
	require.Equal(t, int64(2), n, "only the accounts created under the issuer")
	require.Equal(t, 1, repo.versions[sso.Username(issuerA, "a")])
	require.Zero(t, repo.versions[sso.Username(issuerB, "c")])
	require.Zero(t, repo.versions["kris"], "a linked local account keeps its sessions")
}
