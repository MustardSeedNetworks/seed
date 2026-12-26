package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/api"
	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
	"github.com/MustardSeedNetworks/seed/internal/identity/tokens"
	"github.com/MustardSeedNetworks/seed/internal/identity/users"
	"github.com/MustardSeedNetworks/seed/internal/license"
)

// tokenInstall is an install whose database holds an admin, an operator and a
// deactivated admin, the way a daemon that has been set up leaves it.
func tokenInstall(t *testing.T) *opsInstall {
	t.Helper()
	in := newOpsInstall(t, func(doc map[string]any) {
		setPath(doc, "auth.default_username", "root")
	})
	db := in.openDB()
	for _, account := range []struct{ name, role string }{
		{"root", roles.Admin}, {"ops", roles.Operator}, {"gone", roles.Admin},
	} {
		if _, err := db.CreateUser(t.Context(), account.name, "hash", account.role); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.ChangeUser(t.Context(), "gone", users.Change{Active: new(false)}); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	return in
}

func (in *opsInstall) openDB() *database.DB {
	in.t.Helper()
	db, err := database.Open(in.dbPath)
	if err != nil {
		in.t.Fatal(err)
	}
	return db
}

func (in *opsInstall) runToken(args ...string) (int, string, string) {
	return in.run(append([]string{"token"}, args...)...)
}

// createToken creates a token under a license of its own: the command reads
// the host's, which on a machine that runs Seed is the installed service's.
func (in *opsInstall) createToken(licensed bool, args ...string) (string, error) {
	in.t.Helper()
	mgr, err := license.NewManagerWithDir(in.t.TempDir())
	if err != nil {
		in.t.Fatal(err)
	}
	if licensed {
		if res := mgr.StartTrial(); !res.Success {
			in.t.Fatalf("start trial: %s", res.Message)
		}
	}
	db := in.openDB()
	defer func() { _ = db.Close() }()
	state := newCLIState()
	initCommands(state)
	cmd, _, err := state.rootCmd.Find([]string{"token", "create"})
	if err != nil {
		in.t.Fatal(err)
	}
	if err = cmd.ParseFlags(args); err != nil {
		in.t.Fatal(err)
	}
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetContext(in.t.Context())
	err = runTokenCreate(cmd, newTokenStore(db, mgr, "root"))
	return out.String(), err
}

func tokenCommands() [][]string {
	return [][]string{{"token", "list"}, {"token", "create", "--name", "monitoring"}, {"token", "revoke", "id"}}
}

// TestTokenCommandsLeaveTheSchemaAlone: with an update installed and Seed not
// started since, only the service may change the database.
func TestTokenCommandsLeaveTheSchemaAlone(t *testing.T) {
	in := tokenInstall(t)
	in.exec(`DELETE FROM goose_db_version WHERE version_id = (SELECT MAX(version_id) FROM goose_db_version)`)
	before, _ := in.read(in.dbPath)
	for _, command := range tokenCommands() {
		code, _, stderr := in.run(command...)
		if code == 0 || !strings.Contains(stderr, "has not brought it up to date yet") ||
			!strings.Contains(stderr, "Start Seed, which does that") {
			t.Errorf("%v: exit %d, stderr %q, want a refusal", command, code, stderr)
		}
	}
	if after, _ := in.read(in.dbPath); after != before {
		t.Error("the database was changed")
	}
}

// TestTokenCreateListRevoke: a token made on the host is one the daemon
// accepts, only its hash is stored, revoking ends it, and the audit log has
// both changes (seed#4148).
func TestTokenCreateListRevoke(t *testing.T) {
	in := tokenInstall(t)

	out, err := in.createToken(true, "--name", "monitoring", "--scope", "viewer", "--json")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	var minted api.MintTokenResponse
	if err = json.Unmarshal([]byte(out), &minted); err != nil {
		t.Fatalf("create output %q: %v", out, err)
	}

	db := in.openDB()
	rec, err := database.NewAPITokenRepository(db).FindActiveByHash(t.Context(), tokens.Hash(minted.Token))
	if err != nil {
		t.Fatalf("the daemon would not accept the token: %v", err)
	}
	if rec.OwnerUsername != "root" || rec.Scope != roles.Viewer || rec.Name != "monitoring" {
		t.Errorf("stored token = %+v, want root's viewer token named monitoring", rec)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}

	code, out, errOut := in.runToken("list")
	if code != 0 || !strings.Contains(out, minted.ID) || !strings.Contains(out, "active") {
		t.Errorf("list: exit %d, output %q, stderr %q", code, out, errOut)
	}
	if strings.Contains(out, minted.Token) {
		t.Error("list shows the token itself")
	}

	if code, _, errOut = in.runToken("revoke", minted.ID); code != 0 {
		t.Fatalf("revoke: exit %d: %s", code, errOut)
	}
	if code, _, errOut = in.runToken("revoke", minted.ID); code == 0 || !strings.Contains(errOut, "no active token") {
		t.Errorf("second revoke: exit %d, stderr %q, want a refusal", code, errOut)
	}

	db = in.openDB()
	defer func() { _ = db.Close() }()
	if _, err = database.NewAPITokenRepository(db).
		FindActiveByHash(t.Context(), tokens.Hash(minted.Token)); err == nil {
		t.Error("a revoked token still resolves")
	}
	assertTokenAudited(t, db, minted)
}

func assertTokenAudited(t *testing.T, db *database.DB, minted api.MintTokenResponse) {
	t.Helper()
	entries, err := db.GetAuditLogs(t.Context(), database.AuditLogOptions{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	var actions []string
	for _, e := range entries {
		actions = append(actions, e.Action)
		if e.ResourceID != minted.ID || e.UserAgent != auditClientCLI ||
			strings.Contains(e.NewValueJSON, tokens.Hash(minted.Token)) {
			t.Errorf("audit entry = %+v", e)
		}
	}
	if got := strings.Join(actions, " "); got != "auth.token.revoked auth.token.created" {
		t.Errorf("audited actions = %q", got)
	}
}

func TestTokenCreateRefusals(t *testing.T) {
	tests := []struct {
		name     string
		licensed bool
		args     []string
		want     string
	}{
		{"no license", false, []string{"--name", "x"}, "requires the Pro tier"},
		{
			"scope above the owner",
			true,
			[]string{"--name", "x", "--user", "ops", "--scope", "admin"},
			"exceeds the role of ops",
		},
		{"unknown scope", true, []string{"--name", "x", "--scope", "root"}, "--scope must be"},
		{"unknown account", true, []string{"--name", "x", "--user", "nobody"}, `no active account named "nobody"`},
		{"deactivated account", true, []string{"--name", "x", "--user", "gone"}, `no active account named "gone"`},
		{"blank name", true, []string{"--name", "  "}, "--name must be"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, err := tokenInstall(t).createToken(tt.licensed, tt.args...)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error = %v, want a refusal with %q", err, tt.want)
			}
			if strings.Contains(out, tokens.Prefix) {
				t.Errorf("a refused create printed a token: %q", out)
			}
		})
	}
}

// TestTokenNeedsADatabase: the command does not create the database, which
// would then belong to whoever ran it.
func TestTokenNeedsADatabase(t *testing.T) {
	in := newOpsInstall(t, nil)
	code, _, errOut := in.runToken("list")
	if code == 0 || !strings.Contains(errOut, "start seed serve once") {
		t.Errorf("exit %d, stderr %q", code, errOut)
	}
	if _, exists := in.read(in.dbPath); exists {
		t.Error("seed token list created a database")
	}
}

// TestTokenRefusesADaemonOfAnotherVersion: opening the database migrates it,
// which must not happen under a daemon built for the older schema.
func TestTokenRefusesADaemonOfAnotherVersion(t *testing.T) {
	in := tokenInstall(t)
	in.holdLock(in.serveVersion())
	code, _, errOut := in.runToken("list")
	if code != exitRefused || !strings.Contains(errOut, "restart seed serve") {
		t.Errorf("exit %d, stderr %q, want %d and how to go on", code, errOut, exitRefused)
	}
}
