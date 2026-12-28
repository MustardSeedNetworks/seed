package main

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"time"

	fnd "github.com/MustardSeedNetworks/roots/pkg/license"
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
  seed license activate -k "MSN1.<payload>.<signature>"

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
  seed license activate -k "MSN1.<payload>.<signature>"`,
		PreRunE: licenseWriteGuard("activate -k <KEY>"),
		Run:     func(cmd *cobra.Command, _ []string) { runLicenseActivate(cmd) },
	}
	activateCmd.Flags().StringP("key", "k", "", "License key to activate (MSN1.<payload>.<signature>)")
	_ = activateCmd.MarkFlagRequired("key")
	licenseCmd.AddCommand(activateCmd, newLicenseMoveCmd())

	licenseCmd.AddCommand(&cobra.Command{
		Use:   "deactivate",
		Short: "Remove the current license from this device",
		Long: `Remove the activated license from this device. After deactivation
Seed reverts to the Free tier. The license key itself remains valid and can
be entered again, here or on another device. A trial cannot be started here
afterwards.`,
		Example: `  # Deactivate the current license (revert to Free tier)
  seed license deactivate`,
		PreRunE: licenseWriteGuard("deactivate"),
		Run:     func(_ *cobra.Command, _ []string) { runLicenseDeactivate(state) },
	})

	licenseCmd.AddCommand(&cobra.Command{
		Use:   "trial",
		Short: "Start the 14-day Pro trial",
		Long: `Begin a 14-day trial of the full Pro tier. It can be used once per
installation: removing a license or a trial does not bring it back. To keep
the Pro features, enter a key with ` + "`seed license activate -k <KEY>`" + `.`,
		Example: `  # Start the 14-day Pro trial
  seed license trial`,
		PreRunE: licenseWriteGuard("trial"),
		Run:     func(_ *cobra.Command, _ []string) { runLicenseTrial(state) },
	})

	state.rootCmd.AddCommand(licenseCmd)
}

func newLicenseMoveCmd() *cobra.Command {
	moveCmd := &cobra.Command{
		Use:   "move",
		Short: "Move a license file from where Seed used to keep it",
		Long: `Move the license of an earlier Seed release to where this release reads it.
Releases before 0.304.0 kept the license of a service install under the
service account's home; Seed now reads it from its config directory. The old
file is removed once the new one works. Restart Seed afterwards.`,
		Example: `  # Move the license an earlier release left behind
  sudo -u seed seed license move

  # Name the file, as the log and the banner in the UI do
  sudo -u seed seed license move --from /var/lib/seed/.config/seed/.license`,
		PreRunE: licenseWriteGuard("move"),
		Run:     func(cmd *cobra.Command, _ []string) { runLicenseMove(cmd) },
	}
	moveCmd.Flags().String("from", "", "License file to move (default: where earlier releases kept it)")
	return moveCmd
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
		writeNoLicensing(os.Stdout, err)
		return
	}
	store, err := license.DefaultStore()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	if problem := store.Diagnose(mgr); problem != nil && problem.Reason == license.ReasonMisplaced {
		writeMisplacedLicense(os.Stdout, problem)
		return
	}
	writeLicenseStatus(os.Stdout, os.Stderr, mgr, showToken)
}

// writeNoLicensing reports a host on which licensing cannot start, such as one
// without a machine ID.
func writeNoLicensing(w io.Writer, cause error) {
	_, _ = fmt.Fprintln(w, "Tier:        Free (licensing could not start on this computer)")
	_, _ = fmt.Fprintf(w, "Reason:      %v\n", cause)
	_, _ = fmt.Fprintf(w, "Next step:   %s\n",
		cmp.Or(license.RejectedFor(cause).Hint(), "fix the error above, then restart Seed"))
}

// writeWithdrawnLicense reports a saved key that is no longer accepted.
func writeWithdrawnLicense(w io.Writer) {
	_, _ = fmt.Fprintln(w, "Tier:        Free (the license is not in force)")
	_, _ = fmt.Fprintln(w, "Reason:      this license key is no longer valid")
	_, _ = fmt.Fprintln(w, "Contact Mustard Seed Networks for a new key,")
	_, _ = fmt.Fprintln(w, "then run `seed license activate -k <KEY>` and restart Seed.")
}

const trialNoStart = "the trial has no valid start date on this computer, usually because its clock is wrong"

const trialNoStartStep = "Set the date and time of this computer, then restart Seed.\n" +
	"If that does not help, run `seed license activate -k <KEY>`."

// writeMisplacedLicense reports a license Seed no longer reads (seed#4408).
func writeMisplacedLicense(w io.Writer, problem *license.Problem) {
	_, _ = fmt.Fprintln(w, "Tier:        Free (the license is where Seed no longer reads it)")
	_, _ = fmt.Fprintf(w, "File:        %s\n", problem.File)
	_, _ = fmt.Fprintf(w, "Next step:   %s\n", problem.NextStep())
}

func runLicenseMove(cmd *cobra.Command) {
	from, err := cmd.Flags().GetString("from")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error reading --from flag: %v\n", err)
		os.Exit(1)
	}
	store, err := license.DefaultStore()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	moved, err := store.Move(from)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Move failed: %v\n", err)
		os.Exit(1)
	}
	_, _ = fmt.Fprintf(os.Stdout, "License moved from %s. Restart Seed to use it.\n", moved)
}

// keyID names a license key without disclosing it: the first 12 hex digits of
// its SHA-256, enough to tell two keys apart in a support exchange.
func keyID(key string) string {
	sum := sha256.Sum256([]byte(license.FormatKey(key)))
	return hex.EncodeToString(sum[:])[:12]
}

const renewLicense = "To renew, contact Mustard Seed Networks, " +
	"then run `seed license activate -k <KEY>` and restart Seed.\n"

// licenseTime is a license date as the command prints it. The pages use the
// browser's zone, so it says that this one is UTC.
func licenseTime(t time.Time) string {
	return t.UTC().Format("2006-01-02 15:04 MST")
}

// writeTrialStatus prints a trial, which lasts to its end. Its days are rounded
// up, so 1 is the last 24 hours.
func writeTrialStatus(w io.Writer, mgr *license.Manager) {
	if !mgr.IsActivated() {
		_, _ = fmt.Fprintln(w, "Tier:        Free (the trial has ended)")
		_, _ = fmt.Fprintln(w, "Run `seed license activate -k <KEY>` to continue with a key.")
		return
	}
	_, _ = fmt.Fprintln(w, "Tier:        Trial (Pro features)")
	if remaining := mgr.TrialDaysRemaining(); remaining > 1 {
		_, _ = fmt.Fprintf(w, "Days left:   %d of %d\n", remaining, license.TrialDays)
	} else {
		_, _ = fmt.Fprintln(w, "Days left:   less than a day")
	}
}

// writeUnusableLicense reports a license file that is there and not in use.
func writeUnusableLicense(w io.Writer, mgr *license.Manager) {
	switch license.InactiveReason(mgr) {
	case license.ReasonWithdrawn:
		writeWithdrawnLicense(w)
		return
	case license.ReasonTrialStart:
		_, _ = fmt.Fprintln(w, "Tier:        Free (the trial is not in force)")
		_, _ = fmt.Fprintf(w, "Reason:      %s\n%s\n", trialNoStart, trialNoStartStep)
		return
	}
	status := mgr.LoadStatus()
	_, _ = fmt.Fprintf(w, "Tier:        Free (license state is %s)\n", status)
	_, _ = fmt.Fprintf(w, "Reason:      %v\n", mgr.LoadError())
	if license.InactiveReason(mgr) == fnd.StatusUnreadable.String() {
		_, _ = fmt.Fprintf(w, "Next step:   %s\n", license.UnreadableStep(mgr.LoadError()))
		_, _ = fmt.Fprintln(w, "Neither a trial nor a new key replaces state that cannot be read.")
		return
	}
	_, _ = fmt.Fprintf(w, "Next step:   %s\n",
		cmp.Or(license.RejectedFor(mgr.LoadError()).Hint(), "Enter your current license key."))
	_, _ = fmt.Fprintln(w, "The command is `seed license activate -k <KEY>`. A trial does not replace the license.")
}

// writeLicenseStatus prints the status to w. The key is printed only when
// showToken is set, with a warning to warn, because it is a credential.
func writeLicenseStatus(w, warn io.Writer, mgr *license.Manager, showToken bool) {
	if !mgr.LoadStatus().Usable() {
		writeUnusableLicense(w, mgr)
		return
	}

	state := mgr.GetState()
	if state == nil {
		_, _ = fmt.Fprintln(w, "Tier:        Free (no license activated)")
		if mgr.TrialAvailable() {
			_, _ = fmt.Fprintln(w, "Run `seed license trial` to start a 14-day Pro trial,")
			_, _ = fmt.Fprintln(w, "or `seed license activate -k <KEY>` to enter a key.")
		} else {
			_, _ = fmt.Fprintln(w, "Run `seed license activate -k <KEY>` to enter a key.")
		}
		return
	}

	if state.IsTrialMode {
		writeTrialStatus(w, mgr)
		return
	}

	if !mgr.IsActivated() {
		_, _ = fmt.Fprintf(w, "Tier:        Free (the %s license is not in force)\n", license.Tier(state.Tier))
		switch license.InactiveReason(mgr) {
		case license.ReasonExpired:
			_, _ = fmt.Fprintf(w, "Reason:      expired on %s\n", licenseTime(state.ExpiresAt))
			_, _ = fmt.Fprint(w, "The features of the Free edition still work.\n", renewLicense)
			return
		default:
			_, _ = fmt.Fprintln(w, "Reason:      this license file cannot be opened on this computer")
		}
		_, _ = fmt.Fprintln(w, "Run `seed license activate -k <KEY>` to enter your current license key.")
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
	_, _ = fmt.Fprintf(w, "Activated:   %s\n", licenseTime(state.ActivatedAt))
	expires := "never"
	if !state.ExpiresAt.IsZero() {
		expires = licenseTime(state.ExpiresAt)
	}
	_, _ = fmt.Fprintf(w, "Expires:     %s\n", expires)
	if term := mgr.Term(); term.State == fnd.TermEnding || term.State == fnd.TermLastDays {
		left := "less than a day"
		if term.DaysRemaining > 1 {
			left = fmt.Sprintf("%d days", term.DaysRemaining)
		}
		_, _ = fmt.Fprintf(w, "Warning:     The license ends on %s, in %s.\n%s",
			licenseTime(term.ExpiresAt), left, renewLicense)
	}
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
	_, _ = fmt.Fprintf(os.Stdout, "%s\nRestart Seed to use it.\n", res.Message)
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
	_, _ = fmt.Fprintln(os.Stdout, "License removed. Seed runs in the Free tier after a restart.")
}

func runLicenseTrial(_ *cliState) {
	mgr, err := license.NewManager()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	res := mgr.StartTrial()
	if !res.Success {
		if license.InactiveReason(mgr) == license.ReasonTrialStart {
			res.Message, res.Hint = trialNoStart, trialNoStartStep
		}
		fmt.Fprintln(os.Stderr, activationFailure("Trial", mgr, res))
		os.Exit(1)
	}
	_, _ = fmt.Fprintf(os.Stdout, "%s\nRestart Seed to use it.\n", res.Message)
}

// activationFailure is what a refused key or trial prints: why (roots'
// typed reason, as its message) and the next step when there is one. State
// that cannot be read is named with its reason and seed's own next step:
// roots' message for it suggests re-entering the key, which cannot help.
func activationFailure(action string, mgr *license.Manager, res *license.ActivationResult) string {
	if mgr.LoadStatus() == fnd.StatusUnreadable {
		return fmt.Sprintf("%s failed: the license state cannot be read: %v\nNext step: %s",
			action, mgr.LoadError(), license.UnreadableStep(mgr.LoadError()))
	}
	out := action + " failed: " + res.Message
	if res.Hint != "" {
		out += "\nNext step: " + res.Hint
	}
	return out
}
