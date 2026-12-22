package app

// checksecrets.go keeps health check credentials in the probes table, sealed,
// and nowhere else.

import (
	"context"
	"errors"
	"fmt"

	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/health/probemap"
	"github.com/MustardSeedNetworks/seed/internal/logging"
	"github.com/MustardSeedNetworks/seed/internal/probe"
	"github.com/MustardSeedNetworks/seed/internal/probe/checkers"
)

// NewCheckSecretOpener opens the credentials a check stores, with whatever
// keyring cfg holds when the check runs.
func NewCheckSecretOpener(cfg *config.Config) checkers.SecretOpener {
	return func(stored string) (string, error) { return decryptSecret(cfg, stored) }
}

// DropCheckSecrets removes the check credentials that everyone could read: the
// user name and password in an address, in the probes table and in profiles, and
// all of them in the configuration file, which is only read for them on the
// first start. Call it once the file's checks are in the probes table.
// Everything that can be cleaned is, whatever goes wrong with the rest.
func DropCheckSecrets(ctx context.Context, persist *Persistence, cfg *config.Config, path string) error {
	return errors.Join(cleanChecks(ctx, persist), cleanProfiles(ctx, persist), cfg.DropCheckCredentials(path))
}

func cleanChecks(ctx context.Context, persist *Persistence) error {
	repo := persist.handle().Probes()
	rows, err := repo.ListProbes(ctx, "", "")
	if err != nil {
		return fmt.Errorf("list health checks: %w", err)
	}
	var failed []error
	for _, row := range rows {
		p := dbProbeToModel(row)
		cleaned, cleanErr := cleanAddress(ctx, &p)
		if cleaned && cleanErr == nil {
			cleanErr = repo.UpdateProbe(ctx, modelToDBProbe(p))
		}
		if cleanErr != nil {
			failed = append(failed, fmt.Errorf("clean the address of check %s: %w", row.ID, cleanErr))
		}
	}
	return errors.Join(failed...)
}

// cleanAddress takes a user name and password out of a check's address and says
// so in the log, where the operator finds out why the check no longer signs in.
func cleanAddress(ctx context.Context, p *probe.Probe) (bool, error) {
	message := "Removed the user name and password from the address of a health check"
	if config.UserIn(p.Target) == config.MayHaveUser {
		message = "Cleared the address of a health check: it could not be told apart from one with a password"
	}
	cleaned, err := probemap.CleanAddress(p)
	if cleaned && err == nil {
		logging.GetLogger().WarnContext(ctx, message,
			"check", p.DisplayName, "check_id", p.ID, "kind", p.Kind, "event", "checks.address.cleaned")
	}
	return cleaned, err
}

// cleanProfiles removes what the migration could not: the user name and
// password in the address of a check that the configuration file put in a
// profile.
func cleanProfiles(ctx context.Context, persist *Persistence) error {
	repo := persist.handle().Profiles()
	profiles, err := repo.List(ctx)
	if err != nil {
		return fmt.Errorf("list profiles: %w", err)
	}
	var failed []error
	for _, p := range profiles {
		clean, stripErr := config.StripProfileCredentials(p.ConfigJSON)
		if stripErr != nil {
			logging.GetLogger().WarnContext(ctx, "A profile's settings cannot be read, so they were not checked",
				"profile_id", p.ID, "error", stripErr)
			continue
		}
		if clean == p.ConfigJSON {
			continue
		}
		p.ConfigJSON = clean
		if err = repo.Update(ctx, p); err != nil {
			failed = append(failed, fmt.Errorf("clean profile %s: %w", p.ID, err))
		}
	}
	return errors.Join(failed...)
}

// sealProbes seals the credentials a save brings.
func sealProbes(ctx context.Context, probes []probe.Probe, cfg *config.Config) error {
	for i := range probes {
		// Only the configuration file brings such an address: the API refuses it.
		if _, err := cleanAddress(ctx, &probes[i]); err != nil {
			return fmt.Errorf("clean the address of a check: %w", err)
		}
		if err := probemap.MapCredentials(&probes[i], configKeyring{cfg: cfg}.EncryptValue); err != nil {
			return fmt.Errorf("encrypt the credentials of check %q: %w", probes[i].DisplayName, err)
		}
	}
	return nil
}
