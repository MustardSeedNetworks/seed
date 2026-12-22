package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"

	fnd "github.com/MustardSeedNetworks/roots/pkg/license"
	"github.com/MustardSeedNetworks/roots/pkg/securedir"
	"github.com/spf13/cobra"

	"github.com/MustardSeedNetworks/seed/internal/license"
	"github.com/MustardSeedNetworks/seed/internal/paths"
)

func initLicenseCmd(state *cliState) {
	licenseCmd := &cobra.Command{
		Use:   "license",
		Short: "Manage license activation",
		Long: `The license command handles offline license activation and status
for Seed. Without a license, Seed runs in the Free tier (basic
diagnostics only). Paid tiers:

  • Starter ($299/yr) — Wi-Fi airspace and anomaly analysis,
    higher DNS and certificate monitoring limits, CSV/JSON export
  • Pro ($999/yr)    — everything in Starter plus the Wi-Fi
    clients under each access point, anomaly detection, path
    analysis, live telemetry, advanced compliance, PDF audit
    reports, multiple interfaces, users and clients, SSO, SNMP
    estate, server and BGP polling, DSCP verification, and REST
    API access

A 14-day trial of the full Pro tier is available without a key.`,
		Example: `  # Check the current tier / activation
  seed license status

  # Start a 14-day Pro trial (no key required)
  seed license trial

  # Activate a paid key
  seed license activate -k XXXX-XXXX-XXXX-XXXX

  # Remove the license from this device
  seed license deactivate`,
	}

	statusCmd := &cobra.Command{
		Use:   "status",
		Short: "Show current license status",
		Long: `Print the current license tier, key ID, activation date, expiry,
device hash, and unlocked feature count. With no license active, prints the
Free-tier banner.

The key itself is a credential: anyone holding it can activate the license.
Status shows only a short key ID unless --show-token is given.`,
		Example: `  # Show the active license / trial status
  seed license status

  # Print the full key too, e.g. to move it to a replacement device
  seed license status --show-token`,
		PreRunE: func(_ *cobra.Command, _ []string) error {
			return requireElevation(paths.ResolveConfigPath("", paths.ModeAuto))
		},
		Run: func(cmd *cobra.Command, _ []string) {
			showToken, _ := cmd.Flags().GetBool("show-token")
			runLicenseStatus(showToken)
		},
	}
	statusCmd.Flags().Bool("show-token", false, "Also print the full license key (a credential)")
	licenseCmd.AddCommand(statusCmd)

	activateCmd := &cobra.Command{
		Use:   "activate",
		Short: "Activate a license key",
		Long: `Activate a Seed license key on this device. Validation is fully
offline (Ed25519 signature + device fingerprint); no phone-home. The key is bound
to this device's hash and unlocks the tier features encoded in the key.`,
		Example: `  # Activate a Pro key
  seed license activate -k XXXX-XXXX-XXXX-XXXX

  # The flag is required — this prints the usage
  seed license activate`,
		PreRunE: licenseWriteGuard("activate -k <KEY>"),
		Run:     func(cmd *cobra.Command, _ []string) { runLicenseActivate(cmd) },
	}
	activateCmd.Flags().StringP("key", "k", "", "License key to activate (XXXX-XXXX-XXXX-XXXX)")
	_ = activateCmd.MarkFlagRequired("key")
	licenseCmd.AddCommand(activateCmd)

	licenseCmd.AddCommand(&cobra.Command{
		Use:   "deactivate",
		Short: "Remove the current license from this device",
		Long: `Remove the activated license from this device. After deactivation
Seed reverts to the Free tier. The license key itself remains valid and can
be activated on another device.`,
		Example: `  # Deactivate the current license (revert to Free tier)
  seed license deactivate`,
		PreRunE: licenseWriteGuard("deactivate"),
		Run:     func(_ *cobra.Command, _ []string) { runLicenseDeactivate(state) },
	})

	licenseCmd.AddCommand(&cobra.Command{
		Use:   "trial",
		Short: "Start the 14-day Pro trial",
		Long: `Begin a one-time 14-day trial of the full Pro tier. The trial is
tied to this device's hash and cannot be reset after expiry — activate a
real key with ` + "`seed license activate -k ...`" + ` to continue using Pro
features.`,
		Example: `  # Start the 14-day Pro trial
  seed license trial`,
		PreRunE: licenseWriteGuard("trial"),
		Run:     func(_ *cobra.Command, _ []string) { runLicenseTrial(state) },
	})

	state.rootCmd.AddCommand(licenseCmd)
}

// licenseWriteGuard is the PreRunE of a license verb that writes state. A
// refusal is not a usage mistake, so it prints without the usage text.
func licenseWriteGuard(command string) func(*cobra.Command, []string) error {
	return func(cmd *cobra.Command, _ []string) error {
		cmd.SilenceUsage = true
		return guardLicenseCommand(command)
	}
}

func runLicenseStatus(showToken bool) {
	mgr, err := license.NewManager()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	writeLicenseStatus(os.Stdout, os.Stderr, mgr, showToken)
}

// keyID names a license key without disclosing it: the first 12 hex digits of
// its SHA-256, enough to tell two keys apart in a support exchange.
func keyID(key string) string {
	sum := sha256.Sum256([]byte(license.FormatKey(key)))
	return hex.EncodeToString(sum[:])[:12]
}

// writeLicenseStatus prints the status to w. The key is printed only when
// showToken is set, with a warning to warn, because it is a credential.
func writeLicenseStatus(w, warn io.Writer, mgr *license.Manager, showToken bool) {
	if status := mgr.LoadStatus(); !status.Usable() {
		_, _ = fmt.Fprintf(w, "Tier:        Free (license state is %s)\n", status)
		_, _ = fmt.Fprintf(w, "Reason:      %v\n", mgr.LoadError())
		if status == fnd.StatusUnreadable {
			_, _ = fmt.Fprintf(w, "Next step:   %s\n", unreadableStep(mgr.LoadError()))
			_, _ = fmt.Fprintln(w, "Neither a trial nor a new key replaces state that cannot be read.")
			return
		}
		_, _ = fmt.Fprintln(w, "Re-enter the key with `seed license activate -k <KEY>`;")
		_, _ = fmt.Fprintln(w, "a trial will not replace it.")
		return
	}

	state := mgr.GetState()
	if state == nil {
		_, _ = fmt.Fprintln(w, "Tier:        Free (no license activated)")
		_, _ = fmt.Fprintln(w, "Run `seed license trial` to start a 14-day Pro trial,")
		_, _ = fmt.Fprintln(w, "or `seed license activate -k <KEY>` to enter a key.")
		return
	}

	if state.IsTrialMode {
		remaining := mgr.TrialDaysRemaining()
		_, _ = fmt.Fprintln(w, "Tier:        Trial (Pro features)")
		_, _ = fmt.Fprintf(w, "Days left:   %d of %d\n", remaining, license.TrialDays)
		if remaining <= 0 {
			_, _ = fmt.Fprintln(w, "Trial expired. Run `seed license activate -k <KEY>` to continue.")
		}
		return
	}

	if !mgr.IsActivated() {
		_, _ = fmt.Fprintf(w, "Tier:        Free (the %s license is not in force)\n", license.Tier(state.Tier))
		switch license.InactiveReason(mgr) {
		case license.ReasonExpired:
			_, _ = fmt.Fprintf(w, "Reason:      expired %s\n", state.ExpiresAt.Format("2006-01-02"))
		default:
			_, _ = fmt.Fprintln(w, "Reason:      it was activated on another device")
		}
		_, _ = fmt.Fprintln(w, "Run `seed license activate -k <KEY>` with a current key for this device.")
		return
	}

	_, _ = fmt.Fprintf(w, "Tier:        %s\n", license.Tier(state.Tier))
	_, _ = fmt.Fprintf(w, "Key ID:      %s\n", keyID(state.LicenseKey))
	if showToken {
		_, _ = fmt.Fprintln(
			warn,
			"Warning: the key below is a credential. Anyone who has it can activate this license; "+
				"keep it out of logs, tickets and screen shares.",
		)
		_, _ = fmt.Fprintf(w, "Key:         %s\n", license.FormatKey(state.LicenseKey))
	}
	_, _ = fmt.Fprintf(w, "Activated:   %s\n", state.ActivatedAt.Format("2006-01-02"))
	expires := "never"
	if !state.ExpiresAt.IsZero() {
		expires = state.ExpiresAt.Format("2006-01-02")
	}
	_, _ = fmt.Fprintf(w, "Expires:     %s\n", expires)
	_, _ = fmt.Fprintf(w, "Device:      this device (%s)\n", state.DeviceHash)
	if len(state.Features) > 0 {
		_, _ = fmt.Fprintf(w, "Features:    %d unlocked\n", len(state.Features))
	}
}

func runLicenseActivate(cmd *cobra.Command) {
	key, err := cmd.Flags().GetString("key")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error reading --key flag: %v\n", err)
		os.Exit(1)
	}
	if key == "" {
		fmt.Fprintln(os.Stderr, "Error: --key is required")
		os.Exit(1)
	}

	mgr, mgrErr := license.NewManager()
	if mgrErr != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", mgrErr)
		os.Exit(1)
	}

	res := mgr.Activate(key)
	if !res.Success {
		fmt.Fprintln(os.Stderr, activationFailure("Activation", mgr, res))
		os.Exit(1)
	}
	_, _ = fmt.Fprintln(os.Stdout, res.Message)
}

func runLicenseDeactivate(_ *cliState) {
	mgr, err := license.NewManager()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	if deactErr := mgr.Deactivate(); deactErr != nil {
		fmt.Fprintf(os.Stderr, "Deactivation failed: %v\n", deactErr)
		os.Exit(1)
	}
	_, _ = fmt.Fprintln(os.Stdout, "License removed. Seed will run in the Free tier.")
}

func runLicenseTrial(_ *cliState) {
	mgr, err := license.NewManager()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	res := mgr.StartTrial()
	if !res.Success {
		fmt.Fprintln(os.Stderr, activationFailure("Trial", mgr, res))
		os.Exit(1)
	}
	_, _ = fmt.Fprintln(os.Stdout, res.Message)
}

// activationFailure is what a refused key or trial prints: why (roots'
// typed reason, as its message) and the next step when there is one. State
// that cannot be read is named with its reason and seed's own next step:
// roots' message for it suggests re-entering the key, which cannot help.
func activationFailure(action string, mgr *license.Manager, res *license.ActivationResult) string {
	if mgr.LoadStatus() == fnd.StatusUnreadable {
		return fmt.Sprintf("%s failed: the license state cannot be read: %v\nNext step: %s",
			action, mgr.LoadError(), unreadableStep(mgr.LoadError()))
	}
	out := action + " failed: " + res.Message
	if res.Hint != "" {
		out += "\nNext step: " + res.Hint
	}
	return out
}

// unreadableStep is the fix for license state that cannot be read. The reason
// it is given names the path, and for a path roots securedir refuses, why:
// its owner, a link, or access beyond the trusted accounts.
func unreadableStep(reason error) string {
	if errors.Is(reason, securedir.ErrUntrustedOwner) || errors.Is(reason, securedir.ErrReparsePoint) ||
		errors.Is(reason, securedir.ErrUnsafeAccess) {
		return "seed keeps its license only where this account or root controls it: a regular file, " +
			"in directories they own, with no link on the way. Fix the path named above, " +
			"or run seed as the account that owns it."
	}
	return "restore this account's read access to the path named above."
}
