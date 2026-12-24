// SPDX-License-Identifier: BUSL-1.1

package database_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// withoutCaller are the functions that write to the tables saying who can use
// Seed without checking the caller themselves, each with why.
func withoutCaller() map[string]string {
	return map[string]string{
		// Part of a transaction that has checked.
		"users.go:writeUserChange":   "runs in ChangeUser's transaction",
		"users.go:revokeAPITokens":   "runs in the transaction of the change that ends the tokens",
		"users_mfa.go:removeFactors": "runs in ChangeUser's transaction",
		// There is no session yet, or none is involved.
		"users_sso.go:CreateOIDCUser":     "creates the account a single sign-on admitted",
		"users.go:RestoreBootstrapAdmin":  "runs at start, when there is no administrator",
		"users_mfa.go:resetCredentials":   "is first-run setup, or the recovery on the host",
		"users_mfa.go:clearTOTPSecretsTx": "erases secrets that cannot be opened, at start",
		// A copy of the database that Seed has not started on: the current
		// accounts are applied to it, or carried back after a failed rollback.
		"access_keep.go:run":                "ends the older copy's sessions",
		"access_keep.go:deactivate":         "keeps an account that is off now off",
		"access_keep.go:dropPasskeys":       "drops passkeys that are gone now",
		"access_keep.go:endTokens":          "drops or revokes the older copy's API tokens",
		"access_keep.go:carryAdmin":         "carries an administrator over",
		"access_keep.go:adminRow":           "carries an administrator over",
		"access_keep.go:addPasskeys":        "carries an administrator's passkeys over",
		"access_keep.go:update":             "applies an account's current settings",
		"access_forward.go:forward":         "revokes tokens that were revoked meanwhile",
		"access_forward.go:updateInactive":  "turns off an account that was turned off meanwhile",
		"access_forward.go:forwardPasskeys": "drops passkeys that were removed meanwhile",
		// Stamps and counters.
		"users_auth.go:RecordLoginSuccess":       "records a sign-in",
		"users_auth.go:RecordLoginFailure":       "records a sign-in",
		"repository_api_tokens.go:TouchLastUsed": "stamps a token's use",
		"users_mfa.go:UpdateWebAuthnCredential":  "stores a passkey's counter at sign-in",
		// Only end sessions.
		"users_auth.go:IncrementTokenVersion": "ends sessions",
		"users_sso.go:EndIssuerSessions":      "ends sessions",
	}
}

// TestAccessStatementsCheckTheCaller: a new statement that writes to those
// tables goes through asCaller or beginAsCaller, or is listed above with why it
// does not. It looks at one function at a time: one that checks the caller and
// also writes outside that transaction passes. A write whose table is put
// together at run time fails anywhere, since this could not read it.
func TestAccessStatementsCheckTheCaller(t *testing.T) {
	listed, used := withoutCaller(), map[string]bool{}
	for name, at := range accessWriters(t) {
		used[name] = true
		if _, ok := listed[name]; !ok {
			t.Errorf("%s: %s writes to an access table without checking the caller", at, name)
		}
	}
	for name := range listed {
		if !used[name] {
			t.Errorf("%s is listed and no longer needs to be", name)
		}
	}
}

// accessWriters returns where each function writes to those tables without
// checking the caller, by its file and name.
func accessWriters(t *testing.T) map[string]token.Position {
	t.Helper()
	statement := regexp.MustCompile(
		`(?i)\b(INSERT(\s+OR\s+\w+)?\s+INTO|REPLACE\s+INTO|UPDATE(\s+OR\s+\w+)?|DELETE\s+FROM)\s+` +
			`(["\x60\[]?\w+["\x60\]]?\s*\.\s*)?["\x60\[]?(users|webauthn_credentials|api_tokens)\b`)
	found := map[string]token.Position{}
	fset := token.NewFileSet()
	visit := func(path string, _ fs.DirEntry, err error) error {
		if err != nil || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		for _, decl := range file.Decls {
			name := filepath.Base(path)
			if fn, ok := decl.(*ast.FuncDecl); ok {
				name += ":" + fn.Name.Name
			}
			if at := assembledStatement(decl); at.IsValid() {
				t.Errorf("%s: %s puts the table of a write together at run time", fset.Position(at), name)
			}
			if at := uncheckedStatement(decl, statement); at.IsValid() {
				found[name] = fset.Position(at)
			}
		}
		return nil
	}
	for _, dir := range []string{"../../internal", "../../cmd"} {
		if err := filepath.WalkDir(dir, visit); err != nil {
			t.Fatal(err)
		}
	}
	return found
}

// uncheckedStatement is the first SQL in decl that statement matches, unless
// decl opens its transaction through beginAsCaller.
func uncheckedStatement(decl ast.Decl, statement *regexp.Regexp) token.Pos {
	at, checks := token.NoPos, false
	ast.Inspect(decl, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.BasicLit:
			if n.Kind == token.STRING && statement.MatchString(n.Value) && !at.IsValid() {
				at = n.Pos()
			}
		case *ast.SelectorExpr:
			switch n.Sel.Name {
			case "asCaller", "beginAsCaller", "execUserUpdate", "changeOwnWebAuthnCredential":
				checks = true
			}
		}
		return true
	})
	if checks {
		return token.NoPos
	}
	return at
}

// assembledStatement is the first write in decl whose table a + or a Sprintf
// fills in. Seed's SQL has its keywords in capitals, which tells it from prose.
func assembledStatement(decl ast.Decl) token.Pos {
	open := regexp.MustCompile(
		`\b(INSERT(\s+OR\s+\w+)?\s+INTO|REPLACE\s+INTO|UPDATE(\s+OR\s+\w+)?|DELETE\s+FROM)\s+` +
			`(["\x60\[]?\w+["\x60\]]?\s*\.\s*)?["\x60\[]?(%|["\x60]$)`)
	at := token.NoPos
	ast.Inspect(decl, func(n ast.Node) bool {
		var parts []ast.Expr
		switch n := n.(type) {
		case *ast.BinaryExpr:
			parts = []ast.Expr{n.X, n.Y}
		case *ast.CallExpr:
			if fn, ok := n.Fun.(*ast.SelectorExpr); ok && fn.Sel.Name == "Sprintf" {
				parts = n.Args
			}
		}
		for _, part := range parts {
			if lit, ok := part.(*ast.BasicLit); ok && !at.IsValid() && open.MatchString(lit.Value) {
				at = lit.Pos()
			}
		}
		return true
	})
	return at
}

// TestAssembledStatement: the forms a table can be filled in with are found.
func TestAssembledStatement(t *testing.T) {
	for source, want := range map[string]bool{
		"`UPDATE ` + table + ` SET x = 1`":                true,
		`"DELETE FROM main." + table`:                     true,
		`fmt.Sprintf("INSERT INTO %s (id) VALUES", t)`:    true,
		"`UPDATE users SET ` + columns + ` WHERE id = 1`": false,
		"`SELECT ` + columns + ` FROM users`":             false,
	} {
		file, err := parser.ParseFile(token.NewFileSet(), "", "package p\nvar q = "+source, 0)
		if err != nil {
			t.Fatal(err)
		}
		if got := assembledStatement(file.Decls[0]).IsValid(); got != want {
			t.Errorf("%s: found %v, want %v", source, got, want)
		}
	}
}
