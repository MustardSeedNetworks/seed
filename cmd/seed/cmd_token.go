// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/MustardSeedNetworks/seed/internal/api"
	"github.com/MustardSeedNetworks/seed/internal/app"
	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
	"github.com/MustardSeedNetworks/seed/internal/identity/tokens"
	"github.com/MustardSeedNetworks/seed/internal/identity/users"
	"github.com/MustardSeedNetworks/seed/internal/license"
	"github.com/MustardSeedNetworks/seed/internal/version"
)

// auditClientCLI stands in for the browser in an audit record: a change made
// on the host has no request to take one from.
const auditClientCLI = "seed token (command line)"

// columnGap is the space between the columns of seed token list.
const columnGap = 2

func initTokenCmd(state *cliState) {
	tokenCmd := &cobra.Command{
		Use:   "token",
		Short: "Create, list and revoke API tokens",
		Long: `Manage the API tokens scripts and monitoring use, without the web UI.

A token acts as the account that owns it. These commands open the install's
database, so run them as an account that can write it: root, or the service
account. They work while seed serve is running, and a change takes effect at
once. Every change is written to the audit log.`,
		Example: `  # Create a read-only token for a monitoring script
  seed token create --name monitoring --scope viewer

  # Show every account's tokens
  seed token list

  # Revoke one
  seed token revoke 4f1d2c0b9a8e7d6c5b4a39281706f5e4`,
	}

	createCmd := &cobra.Command{
		Use:   "create",
		Short: "Create an API token and print it once",
		Long: `Create an API token and print it once. Only its hash is stored, so copy it
now. API tokens need a Pro license or an active trial.

--scope caps what the token may do: viewer reads, operator also changes
settings and runs tests, admin also manages accounts. It cannot exceed the
owner's role.`,
		Example: `  # Read-only token owned by the admin account
  seed token create --name monitoring --scope viewer

  # Owned by another account, with machine-readable output
  seed token create --name backup --user netops --json`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cmd.SilenceUsage = true
			return withTokenStore(cmd, state, runTokenCreate)
		},
	}
	createCmd.Flags().String("name", "", "Label that says what the token is for (required, up to 64 characters)")
	createCmd.Flags().String("scope", roles.Viewer, "Cap on the token: viewer, operator or admin")
	createCmd.Flags().String("user", "", "Account that owns the token (default: the admin named at setup)")
	createCmd.Flags().Bool("json", false, "Output the token as JSON")
	addWorkDirFlag(createCmd)
	if err := createCmd.MarkFlagRequired("name"); err != nil {
		panic(err)
	}

	listCmd := &cobra.Command{
		Use:   "list",
		Short: "List every account's API tokens",
		Long: `List every account's API tokens, with their owner, scope and last use.
A token itself is never shown again after it is created.`,
		Example: `  seed token list
  seed token list --json`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cmd.SilenceUsage = true
			return withTokenStore(cmd, state, runTokenList)
		},
	}
	listCmd.Flags().Bool("json", false, "Output the list as JSON")
	addWorkDirFlag(listCmd)

	revokeCmd := &cobra.Command{
		Use:   "revoke <id>",
		Short: "Revoke an API token",
		Long: `Revoke an API token by the ID that seed token list shows. Anything using it
is refused from the next request on. It cannot be undone.`,
		Example: `  seed token revoke 4f1d2c0b9a8e7d6c5b4a39281706f5e4`,
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cmd.SilenceUsage = true
			return withTokenStore(cmd, state, func(cmd *cobra.Command, st tokenStore) error {
				return st.revoke(cmd.Context(), cmd.OutOrStdout(), args[0])
			})
		},
	}
	addWorkDirFlag(revokeCmd)

	tokenCmd.AddCommand(createCmd, listCmd, revokeCmd)
	state.rootCmd.AddCommand(tokenCmd)
}

// tokenStore is the use-cases the token commands share with the API.
type tokenStore struct {
	tokens *tokens.Service
	users  *users.Service
	audit  func(context.Context, app.AuditRecord) error
	// admin is the account named at setup.
	admin string
}

// ownedToken is a token in the CLI's list, which spans accounts.
type ownedToken struct {
	api.TokenListItem

	Owner string `json:"owner"`
}

// withTokenStore opens the install's database and runs fn over it. Opening it
// beside a running daemon is safe: both use the write-ahead log, and only the daemon
// changes the schema. While an update is unfinished it refuses, as the other
// commands that change the data do. The service account cannot see that yet.
func withTokenStore(cmd *cobra.Command, state *cliState, fn func(*cobra.Command, tokenStore) error) error {
	l, err := resolveLayout(state, cmd)
	if err != nil {
		return err
	}
	if err = l.checkFinished(); err != nil {
		return err
	}
	if err = l.actAsOwner(); err != nil {
		return err
	}
	if err = checkState(l.DBPath); err != nil {
		return err
	}
	exists, err := fileExists(l.DBPath)
	if err != nil {
		return err
	}
	if !exists {
		return fmt.Errorf("no database at %s: start seed serve once, then run this again", l.DBPath)
	}
	daemon, err := l.queryDaemon(cmd.Context())
	if err != nil {
		return err
	}
	if daemon.Version != "" && daemon.Version != version.GetVersion() {
		return withExitCode(exitRefused, fmt.Errorf(
			"seed serve is running version %s and this command is %s: restart seed serve, then run this again",
			daemon.Version, version.GetVersion()))
	}
	cfg, err := config.LoadForCommand(l.ConfigPath)
	if err != nil {
		return fmt.Errorf("load config %s: %w", l.ConfigPath, err)
	}
	mgr, err := license.NewManager()
	if err != nil {
		return fmt.Errorf("read the license: %w", err)
	}
	db, err := database.OpenAsIs(l.DBPath)
	if err != nil {
		return fmt.Errorf("open database %s: %w", l.DBPath, err)
	}
	defer func() { _ = db.Close() }()

	return fn(cmd, newTokenStore(db, mgr, cfg.Auth.DefaultUsername))
}

func newTokenStore(db *database.DB, mgr *license.Manager, admin string) tokenStore {
	persistence := app.NewPersistence(db)
	persist := func() *app.Persistence { return persistence }
	return tokenStore{
		tokens: app.NewIdentityTokens(persist, func() *license.Manager { return mgr }),
		users:  app.NewIdentityUsers(persist),
		audit:  app.NewAuditLog(persist),
		admin:  admin,
	}
}

func runTokenCreate(cmd *cobra.Command, st tokenStore) error {
	name, err := cmd.Flags().GetString("name")
	if err != nil {
		return err
	}
	scope, err := cmd.Flags().GetString("scope")
	if err != nil {
		return err
	}
	owner, err := cmd.Flags().GetString("user")
	if err != nil {
		return err
	}
	asJSON, err := cmd.Flags().GetBool("json")
	if err != nil {
		return err
	}
	rec, plaintext, err := st.create(cmd.Context(), firstSet(owner, st.admin), name, scope)
	if err != nil {
		return err
	}
	out := cmd.OutOrStdout()
	if asJSON {
		return writeIndentedJSON(out, api.MintTokenResponse{
			ID: rec.ID, Name: rec.Name, Token: plaintext, Prefix: rec.Prefix,
			CreatedAt: rec.CreatedAt, Scope: rec.Scope,
		})
	}
	_, err = fmt.Fprintf(out, "Created API token %q for %s (ID %s).\nCopy it now; it is not shown again:\n\n%s\n",
		rec.Name, rec.OwnerUsername, rec.ID, plaintext)
	return err
}

// create mints a token under the rules POST /tokens applies: a label, a scope
// within the owner's role, and a license that includes the REST API.
func (st tokenStore) create(ctx context.Context, owner, name, scope string) (tokens.Record, string, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > tokens.NameMaxLen {
		return tokens.Record{}, "", fmt.Errorf("--name must be 1 to %d characters", tokens.NameMaxLen)
	}
	if !roles.IsValid(scope) {
		return tokens.Record{}, "", errors.New("--scope must be viewer, operator or admin")
	}
	user, err := st.users.Get(ctx, owner)
	if errors.Is(err, users.ErrUserNotFound) || (err == nil && !user.IsActive) {
		return tokens.Record{}, "", fmt.Errorf("no active account named %q: choose one with --user", owner)
	}
	if err != nil {
		return tokens.Record{}, "", fmt.Errorf("read account %s: %w", owner, err)
	}
	if roles.Rank(scope) > roles.Rank(user.Role) {
		return tokens.Record{}, "", fmt.Errorf("--scope %s exceeds the role of %s, which is %s",
			scope, user.Username, user.Role)
	}
	rec, plaintext, err := tokens.New(user.Username, name, scope)
	if err != nil {
		return tokens.Record{}, "", fmt.Errorf("generate token: %w", err)
	}
	if err = st.tokens.Mint(ctx, rec); err != nil {
		if errors.Is(err, tokens.ErrMintingNotAllowed) {
			err = fmt.Errorf("%w: run seed license status to see this install's license", err)
		}
		return tokens.Record{}, "", err
	}
	if err = st.audit(ctx, app.AuditRecord{
		Action: api.AuditPATCreated, ResourceType: api.AuditResourceToken, ResourceID: rec.ID,
		After: api.NewTokenListItem(rec), UserAgent: auditClientCLI,
	}); err != nil {
		return tokens.Record{}, "", errors.Join(
			fmt.Errorf("the token was revoked because the audit log could not record it: %w", err),
			st.tokens.Revoke(ctx, rec.ID, rec.OwnerUsername))
	}
	return rec, plaintext, nil
}

func (st tokenStore) list(ctx context.Context) ([]ownedToken, error) {
	accounts, err := st.users.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("list accounts: %w", err)
	}
	all := []ownedToken{}
	for _, account := range accounts {
		rows, listErr := st.tokens.List(ctx, account.Username)
		if listErr != nil {
			return nil, fmt.Errorf("list the tokens of %s: %w", account.Username, listErr)
		}
		for _, row := range rows {
			all = append(all, ownedToken{TokenListItem: api.NewTokenListItem(row), Owner: account.Username})
		}
	}
	return all, nil
}

func runTokenList(cmd *cobra.Command, st tokenStore) error {
	asJSON, err := cmd.Flags().GetBool("json")
	if err != nil {
		return err
	}
	all, err := st.list(cmd.Context())
	if err != nil {
		return err
	}
	out := cmd.OutOrStdout()
	if asJSON {
		return writeIndentedJSON(out, all)
	}
	if len(all) == 0 {
		_, err = fmt.Fprintln(out, "No API tokens.")
		return err
	}
	table := tabwriter.NewWriter(out, 0, 0, columnGap, ' ', 0)
	_, _ = fmt.Fprintln(table, "ID\tNAME\tOWNER\tSCOPE\tCREATED\tLAST USED\tSTATUS")
	for _, t := range all {
		status := "active"
		if !t.RevokedAt.IsZero() {
			status = "revoked"
		}
		_, _ = fmt.Fprintf(
			table,
			"%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
			t.ID,
			t.Name,
			t.Owner,
			firstSet(t.Scope, "none, no longer works"),
			day(t.CreatedAt),
			day(t.LastUsedAt),
			status,
		)
	}
	return table.Flush()
}

func day(t time.Time) string {
	if t.IsZero() {
		return "never"
	}
	return t.Format(time.DateOnly)
}

func (st tokenStore) revoke(ctx context.Context, out io.Writer, id string) error {
	all, err := st.list(ctx)
	if err != nil {
		return err
	}
	for _, t := range all {
		if t.ID != id || !t.RevokedAt.IsZero() {
			continue
		}
		if err = st.tokens.Revoke(ctx, id, t.Owner); err != nil {
			return fmt.Errorf("revoke token %s: %w", id, err)
		}
		after := t.TokenListItem
		after.RevokedAt = time.Now().UTC()
		if err = st.audit(ctx, app.AuditRecord{
			Action: api.AuditPATRevoked, ResourceType: api.AuditResourceToken, ResourceID: id,
			Before: t.TokenListItem, After: after, UserAgent: auditClientCLI,
		}); err != nil {
			return fmt.Errorf("token %s is revoked, but the audit log could not record it: %w", id, err)
		}
		_, err = fmt.Fprintf(out, "Revoked API token %q of %s.\n", t.Name, t.Owner)
		return err
	}
	return fmt.Errorf("no active token has the ID %q: run seed token list to see them", id)
}

func writeIndentedJSON(out io.Writer, v any) error {
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}
