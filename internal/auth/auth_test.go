package auth_test

// Test suite validates password verification, the session epoch and the
// user-store paths of the auth manager.

import (
	"context"
	"errors"
	"testing"

	fndpw "github.com/MustardSeedNetworks/roots/pkg/password"

	"github.com/MustardSeedNetworks/seed/internal/auth"
	"github.com/MustardSeedNetworks/seed/internal/identity/users"
	"github.com/MustardSeedNetworks/seed/internal/testutil"
)

func TestNewManager(t *testing.T) {
	defaults := testutil.GetTestDefaults()
	m := auth.NewManager(defaults.Auth.Username, defaults.Auth.PasswordHash)
	if m.ManagerUsername() != defaults.Auth.Username {
		t.Errorf("expected username %s, got %s", defaults.Auth.Username, m.ManagerUsername())
	}
	if m.HasUserStore() {
		t.Error("a new manager has no user store")
	}
	m.SetUserStore(newMockUserStore())
	if !m.HasUserStore() {
		t.Error("HasUserStore = false after SetUserStore")
	}
}

func TestVerifyPasswordOnlyInMemory(t *testing.T) {
	defaults := testutil.GetTestDefaults()
	m := auth.NewManager(defaults.Auth.Username, defaults.Auth.PasswordHash)

	tests := []struct {
		name     string
		username string
		password string
		wantErr  error
	}{
		{"valid credentials", defaults.Auth.Username, defaults.Auth.Password, nil},
		{"wrong username", "wronguser", defaults.Auth.Password, auth.ErrInvalidCredentials},
		{"wrong password", defaults.Auth.Username, "wrongpassword", auth.ErrInvalidCredentials},
		{"empty username", "", defaults.Auth.Password, auth.ErrInvalidCredentials},
		{"empty password", defaults.Auth.Username, "", auth.ErrInvalidCredentials},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := m.VerifyPasswordOnly(context.Background(), tt.username, tt.password)
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("VerifyPasswordOnly = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestIsDefaultPasswordHash(t *testing.T) {
	secureHash, err := fndpw.Hash("quokka lantern orbit marmalade thistle")
	if err != nil {
		t.Fatalf("failed to hash password: %v", err)
	}
	tests := []struct {
		name string
		hash string
		want bool
	}{
		{"empty hash is unclaimed", "", true},
		{"setup placeholder is unclaimed", auth.SetupModePlaceholder, true},
		{"a real hash is claimed", secureHash, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := auth.IsDefaultPasswordHash(tt.hash); got != tt.want {
				t.Errorf("IsDefaultPasswordHash = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestEpoch: the session epoch is the stored token version, and 0, which no
// session matches, whenever it cannot be read.
func TestEpoch(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		store   func() *mockUserStore
		account string
		want    uint64
	}{
		{"no user store", nil, "admin", 0},
		{"unknown account", newMockUserStore, "ghost", 0},
		{"store error", func() *mockUserStore {
			s := newMockUserStore()
			s.tokenVersions["admin"] = 3
			s.versionErr = errors.New("database is locked")
			return s
		}, "admin", 0},
		{"negative version", func() *mockUserStore {
			s := newMockUserStore()
			s.tokenVersions["admin"] = -1
			return s
		}, "admin", 0},
		{"stored version", func() *mockUserStore {
			s := newMockUserStore()
			s.tokenVersions["admin"] = 7
			return s
		}, "admin", 7},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			m := auth.NewManager("admin", "")
			if tt.store != nil {
				m.SetUserStore(tt.store())
			}
			if got := m.Epoch(tt.account); got != tt.want {
				t.Errorf("Epoch(%q) = %d, want %d", tt.account, got, tt.want)
			}
		})
	}
}

// mockUserStore is a mock implementation of UserStore for testing.
type mockUserStore struct {
	passwords     map[string]string
	tokenVersions map[string]int
	clientIDs     map[string]string
	locked        map[string]bool
	successes     map[string]int
	failures      map[string]int
	clientErr     error
	versionErr    error
	hashErr       error
	lockErr       error
}

func newMockUserStore() *mockUserStore {
	return &mockUserStore{
		passwords:     make(map[string]string),
		tokenVersions: make(map[string]int),
		clientIDs:     make(map[string]string),
		locked:        make(map[string]bool),
		successes:     make(map[string]int),
		failures:      make(map[string]int),
	}
}

func (m *mockUserStore) GetPasswordHash(_ context.Context, username string) (string, error) {
	if m.hashErr != nil {
		return "", m.hashErr
	}
	if hash, ok := m.passwords[username]; ok {
		return hash, nil
	}
	return "", users.ErrUserNotFound
}

func (m *mockUserStore) GetTokenVersion(_ context.Context, username string) (int, error) {
	if m.versionErr != nil {
		return 0, m.versionErr
	}
	if v, ok := m.tokenVersions[username]; ok {
		return v, nil
	}
	return 0, nil
}

func (m *mockUserStore) GetClientID(_ context.Context, username string) (string, error) {
	if m.clientErr != nil {
		return "", m.clientErr
	}
	if c, ok := m.clientIDs[username]; ok {
		return c, nil
	}
	return auth.DefaultClientID, nil
}

func (m *mockUserStore) RecordLoginSuccess(_ context.Context, username string) error {
	m.successes[username]++
	return nil
}

func (m *mockUserStore) RecordLoginFailure(ctx context.Context, username string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	m.failures[username]++
	return nil
}

func (m *mockUserStore) IsLocked(_ context.Context, username string) (bool, error) {
	return m.locked[username], m.lockErr
}

func TestVerifyPasswordOnlyWithUserStore(t *testing.T) {
	defaults := testutil.GetTestDefaults()
	hash, err := fndpw.Hash("storepassword")
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	tests := []struct {
		name     string
		username string
		locked   bool
		wantErr  error
	}{
		{"store user signs in", "storeuser", false, nil},
		// A locked user gets the same answer as a wrong password, so the lock
		// does not confirm the account exists.
		{"locked user is refused", "storeuser", true, auth.ErrInvalidCredentials},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := auth.NewManager(defaults.Auth.Username, defaults.Auth.PasswordHash)
			store := newMockUserStore()
			store.passwords["storeuser"] = hash
			store.locked["storeuser"] = tt.locked
			m.SetUserStore(store)

			verifyErr := m.VerifyPasswordOnly(context.Background(), tt.username, "storepassword")
			if !errors.Is(verifyErr, tt.wantErr) {
				t.Errorf("VerifyPasswordOnly = %v, want %v", verifyErr, tt.wantErr)
			}
		})
	}
}

func TestVerifyStepUpPasswordCountsFailuresAndNeverClearsThem(t *testing.T) {
	defaults := testutil.GetTestDefaults()
	hash, err := fndpw.Hash("operator-password")
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	tests := []struct {
		name          string
		username      string
		password      string
		locked        bool
		verify        func(*auth.Manager, context.Context, string, string) error
		wantErr       bool
		wantFailures  int
		wantSuccesses int
	}{
		{
			"step-up right password leaves the count alone", "op", "operator-password", false,
			(*auth.Manager).VerifyStepUpPassword, false, 0, 0,
		},
		{
			"step-up wrong password counts toward the lock", "op", "wrong", false,
			(*auth.Manager).VerifyStepUpPassword, true, 1, 0,
		},
		{
			"step-up for a locked user is refused", "op", "operator-password", true,
			(*auth.Manager).VerifyStepUpPassword, true, 0, 0,
		},
		{
			"step-up for an unknown user counts like sign-in", "ghost", "operator-password", false,
			(*auth.Manager).VerifyStepUpPassword, true, 1, 0,
		},
		{
			"sign-in right password still clears the count", "op", "operator-password", false,
			(*auth.Manager).VerifyPasswordOnly, false, 0, 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := auth.NewManager(defaults.Auth.Username, defaults.Auth.PasswordHash)
			store := newMockUserStore()
			store.passwords["op"] = hash
			store.locked["op"] = tt.locked
			m.SetUserStore(store)

			verifyErr := tt.verify(m, t.Context(), tt.username, tt.password)
			if (verifyErr != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", verifyErr, tt.wantErr)
			}
			if store.failures[tt.username] != tt.wantFailures || store.successes[tt.username] != tt.wantSuccesses {
				t.Errorf("failures %d successes %d, want %d and %d",
					store.failures[tt.username], store.successes[tt.username], tt.wantFailures, tt.wantSuccesses)
			}
		})
	}
}

// Hanging up before the answer does not save a caller the failed attempt.
func TestWrongPasswordIsCountedAfterTheCallerHangsUp(t *testing.T) {
	hash, err := fndpw.Hash("operator-password")
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	m := auth.NewManager("op", "")
	store := newMockUserStore()
	store.passwords["op"] = hash
	m.SetUserStore(store)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	if err = m.VerifyPasswordOnly(ctx, "op", "wrong"); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Errorf("err = %v, want ErrInvalidCredentials", err)
	}
	if store.failures["op"] != 1 {
		t.Errorf("failures = %d, want 1", store.failures["op"])
	}
}

// A store that cannot be read refuses the right password, and the attempt is
// not a wrong password: nothing is counted toward the lock.
func TestVerifyPasswordRefusesWhenTheStoreCannotBeRead(t *testing.T) {
	hash, err := fndpw.Hash("operator-password")
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	readErr := errors.New("database is locked")
	reads := map[string]func(*mockUserStore){
		"lock state":    func(s *mockUserStore) { s.lockErr = readErr },
		"password hash": func(s *mockUserStore) { s.hashErr = readErr },
	}
	checks := map[string]func(*auth.Manager, context.Context, string, string) error{
		"sign-in": (*auth.Manager).VerifyPasswordOnly,
		"step-up": (*auth.Manager).VerifyStepUpPassword,
	}
	for read, breakRead := range reads {
		for check, verify := range checks {
			t.Run(check+"/"+read, func(t *testing.T) {
				m := auth.NewManager("op", "")
				store := newMockUserStore()
				store.passwords["op"] = hash
				breakRead(store)
				m.SetUserStore(store)

				verifyErr := verify(m, t.Context(), "op", "operator-password")
				if !errors.Is(verifyErr, auth.ErrStoreUnreadable) || !errors.Is(verifyErr, readErr) {
					t.Errorf("err = %v, want ErrStoreUnreadable wrapping the cause", verifyErr)
				}
				if errors.Is(verifyErr, auth.ErrInvalidCredentials) || store.failures["op"] != 0 ||
					store.successes["op"] != 0 {
					t.Errorf("err %v, failures %d, successes %d: want nothing counted",
						verifyErr, store.failures["op"], store.successes["op"])
				}
			})
		}
	}
}
