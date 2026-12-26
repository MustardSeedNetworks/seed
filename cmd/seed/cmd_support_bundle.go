// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/securedir"
	"github.com/MustardSeedNetworks/roots/pkg/supportbundle"
	"github.com/spf13/cobra"

	"github.com/MustardSeedNetworks/seed/internal/api"
	"github.com/MustardSeedNetworks/seed/internal/fsutil"
	"github.com/MustardSeedNetworks/seed/internal/license"
	"github.com/MustardSeedNetworks/seed/internal/support"
	"github.com/MustardSeedNetworks/seed/internal/version"
)

const (
	// bundleLogBytes is how much of the log a bundle carries. A bundle is
	// mailed, and the last few megabytes hold the failure.
	bundleLogBytes = 4 << 20
	keyringEnv     = "SEED_CREDENTIAL_KEY"
)

func initSupportBundleCmd(state *cliState) {
	bundleCmd := &cobra.Command{
		Use:   "support-bundle",
		Short: "Collect redacted diagnostics for support",
		Long: `Collect one archive of diagnostics: the daemon's /__version, the config, the end
of the log, OS information and the platform report.

Credentials are removed before anything is written: every config value under a
key that names a credential (password, token, secret, community, API key,
license, hash) is replaced, and the log tail is scrubbed of those same values
and of any setup code or recovery token still valid, plus anything shaped like
an API token, bearer token, JWT, key=value credential or PEM private key. TLS
private keys, the credential keyring and the database are never read.

A config that Seed cannot use is left out, and the manifest says what is wrong
with it. If it cannot be read at all, the log is left out too.

Read the bundle before sending it. It is redacted, not anonymised: addresses,
interface names and device names are still in it.`,
		Example: `  # Write seed-support-<timestamp>.tar.gz in the current directory
  seed support-bundle

  # Choose the output file
  seed support-bundle -o /tmp/seed-support.tar.gz`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cmd.SilenceUsage = true
			return runSupportBundle(cmd, state)
		},
	}
	bundleCmd.Flags().StringP("output", "o", "", "output archive (default: seed-support-<timestamp>.tar.gz)")
	addWorkDirFlag(bundleCmd)
	state.rootCmd.AddCommand(bundleCmd)
}

func runSupportBundle(cmd *cobra.Command, state *cliState) error {
	output, err := cmd.Flags().GetString("output")
	if err != nil {
		return err
	}
	in, err := findInstall(state, cmd)
	if err != nil {
		return err
	}
	if in.problem != nil {
		_, _ = fmt.Fprintf(cmd.ErrOrStderr(),
			"The config cannot be used, so the bundle leaves it out: %v\n", in.problem)
	}
	now := time.Now().UTC()
	files, secrets, err := collectBundle(cmd, in, now)
	if err != nil {
		return err
	}
	output, err = writeArchive(output, "seed-support-"+now.Format(archiveTime), func(w io.Writer) error {
		return support.WriteBundle(w, files, secrets)
	})
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(cmd.OutOrStdout(),
		"Support bundle written to %s (%d files). Read it before you send it: it is redacted, not anonymised.\n",
		output, len(files))
	return err
}

// bundleManifest is the bundle's first file: what ran, on what, when, and
// where this install keeps its files.
type bundleManifest struct {
	CollectedAt string            `json:"collectedAt"`
	Build       version.BuildInfo `json:"build"`
	OS          string            `json:"os"`
	Arch        string            `json:"arch"`
	CPUs        int               `json:"cpus"`
	GoVersion   string            `json:"goVersion"`
	OSRelease   string            `json:"osRelease,omitempty"`
	ConfigPath  string            `json:"configPath"`
	WorkDir     string            `json:"workDir"`
	LogFile     string            `json:"logFile"`
	ConfigFound bool              `json:"configFound"`
	LogFound    bool              `json:"logFound"`
	// ConfigProblem is why Seed does not start with this config.
	ConfigProblem string `json:"configProblem,omitempty"`
	// Unreadable says which secrets could not be read, so that the bundle was
	// not searched for them.
	Unreadable string `json:"unreadable,omitempty"`
}

// webhookError starts an error in which an older release quoted a webhook's
// address, whose path is a credential that nothing in the text names.
var webhookError = regexp.MustCompile(`(post alert \d+: |build request: parse |url is unparseable: ).*`)

// collectBundle gathers the bundle's files and the credential values found
// while redacting the config, which the bundle writer removes from every file.
func collectBundle(cmd *cobra.Command, in foundInstall, now time.Time) ([]support.File, []string, error) {
	l := in.layout
	manifest := bundleManifest{
		CollectedAt: now.Format(time.RFC3339),
		Build:       version.Info(),
		OS:          runtime.GOOS,
		Arch:        runtime.GOARCH,
		CPUs:        runtime.NumCPU(),
		GoVersion:   runtime.Version(),
		OSRelease:   osRelease(),
		ConfigPath:  l.ConfigPath,
		WorkDir:     l.WorkDir,
		LogFile:     l.LogFile,
	}
	if in.problem != nil {
		manifest.ConfigProblem = in.problem.Error()
	}
	secrets := ambientSecrets()
	codes, err := supportbundle.SecretFiles(api.OneTimeCodeFiles(filepath.Dir(l.DBPath))...)
	if err != nil {
		manifest.Unreadable = err.Error()
		_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "The bundle was not searched for every code: %v\n", err)
	}
	secrets = append(secrets, codes...)

	var files []support.File
	configDoc, found, configErr := redactedConfig(l.ConfigPath)
	manifest.ConfigFound = found || configErr != nil
	secrets = append(secrets, configDoc.secrets...)
	// A credential under a misspelled name would not be recognised.
	if found && in.problem == nil {
		files = append(files, support.File{Name: "config.json", Text: string(configDoc.data)})
	}

	daemon, err := l.queryDaemon(cmd.Context())
	if err != nil {
		daemon = daemonStatus{Error: err.Error()}
	}
	daemonDoc, err := json.MarshalIndent(daemon, "", "  ")
	if err != nil {
		return nil, nil, fmt.Errorf("render daemon status: %w", err)
	}
	files = append(files, support.File{Name: "daemon.json", Text: string(daemonDoc) + "\n"})

	// Its time is in it: it can be old when Seed does not run.
	noted, err := os.ReadFile(filepath.Join(filepath.Dir(l.DBPath), api.InterfaceInUseFile))
	if err == nil {
		files = append(files, support.File{Name: api.InterfaceInUseFile, Text: string(noted) + "\n"})
	} else if !errors.Is(err, os.ErrNotExist) {
		_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "The bundle does not say which interface Seed uses: %v\n", err)
	}

	var platform bytes.Buffer
	runPlatform(&platform)
	files = append(files, support.File{Name: "platform.txt", Text: platform.String()})

	logTail, logFound, err := readLogTail(l.LogFile)
	if err != nil {
		return nil, nil, err
	}
	manifest.LogFound = logFound
	// Without the config's secrets, the log cannot be searched for them.
	if logFound && configErr == nil {
		files = append(files, support.File{
			Name: "logs/seed.log",
			Text: webhookError.ReplaceAllString(string(logTail), "${1}[REDACTED]"),
		})
	} else if logFound {
		_, _ = fmt.Fprintln(cmd.ErrOrStderr(),
			"The log is left out too: the config cannot be read, so its credentials cannot be removed from the log.")
	}

	manifestDoc, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return nil, nil, fmt.Errorf("render manifest: %w", err)
	}
	return append([]support.File{{Name: "manifest.json", Text: string(manifestDoc) + "\n"}}, files...), secrets, nil
}

type redactedDoc struct {
	data    []byte
	secrets []string
}

// redactedConfig reads the config file as a document and redacts it. A missing
// file is reported as not found rather than failing the bundle: a host where
// seed never ran is exactly the host support gets asked about.
func redactedConfig(configPath string) (redactedDoc, bool, error) {
	root, base, err := fsutil.RootAt(configPath)
	if errors.Is(err, os.ErrNotExist) {
		return redactedDoc{}, false, nil
	}
	if err != nil {
		return redactedDoc{}, false, fmt.Errorf("open %s: %w", configPath, err)
	}
	defer func() { _ = root.Close() }()
	raw, err := root.ReadFile(base)
	if errors.Is(err, os.ErrNotExist) {
		return redactedDoc{}, false, nil
	}
	if err != nil {
		return redactedDoc{}, false, fmt.Errorf("read %s: %w", configPath, err)
	}
	data, secrets, err := support.RedactJSON(raw)
	if err != nil {
		return redactedDoc{}, false, fmt.Errorf("%s: %w", configPath, err)
	}
	return redactedDoc{data: data, secrets: secrets}, true, nil
}

func readLogTail(logFile string) ([]byte, bool, error) {
	root, base, err := fsutil.RootAt(logFile)
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("open %s: %w", logFile, err)
	}
	defer func() { _ = root.Close() }()
	file, err := root.Open(base)
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("open %s: %w", logFile, err)
	}
	defer func() { _ = file.Close() }()
	data, err := support.TailBytes(file, bundleLogBytes)
	if err != nil {
		return nil, false, fmt.Errorf("read %s: %w", logFile, err)
	}
	return data, true, nil
}

// ambientSecrets are credentials that live outside the config file but can
// still show up in a log line: the credential-key environment override, and
// the activated license key. The license is best effort: a host that never
// activated one has none to hide.
func ambientSecrets() []string {
	var secrets []string
	if value := os.Getenv(keyringEnv); value != "" {
		secrets = append(secrets, value)
	}
	if mgr, err := license.NewManager(); err == nil {
		if activation := mgr.GetState(); activation != nil && activation.LicenseKey != "" {
			secrets = append(secrets, activation.LicenseKey)
		}
	}
	return secrets
}

// osRelease names the Linux distribution, the first thing support asks for.
func osRelease() string {
	if runtime.GOOS != "linux" {
		return ""
	}
	data, err := os.ReadFile("/etc/os-release")
	if err != nil {
		return ""
	}
	for line := range strings.SplitSeq(string(data), "\n") {
		if value, ok := strings.CutPrefix(line, "PRETTY_NAME="); ok {
			return strings.Trim(value, `"`)
		}
	}
	return ""
}

// writeArchive creates the archive that createArchive names, so that only the
// operator and the system's administrators can open it: a bundle describes the
// host and a backup holds its keys. It returns the archive's path. The archive
// is removed again if the write fails, because an operator must never mail a
// truncated bundle believing it complete.
func writeArchive(output, stem string, write func(io.Writer) error) (string, error) {
	file, output, err := createArchive(output, stem)
	if err != nil {
		return "", err
	}
	writeErr := write(file)
	closeErr := file.Close()
	if failed := errors.Join(writeErr, closeErr); failed != nil {
		_ = os.Remove(output)
		return "", fmt.Errorf("write %s: %w", output, failed)
	}
	return output, nil
}

// createArchive creates the archive at output, which must not exist. Without an
// output it is named stem, with a number behind it if that is taken: two can be
// made within the second that stem names.
func createArchive(output, stem string) (*os.File, string, error) {
	if output == "" {
		file, path, err := securedir.CreateNextFile(stem, archiveSuffix, serviceDirs())
		if err != nil {
			return nil, "", fmt.Errorf("create %s: %w", stem+archiveSuffix, err)
		}
		return file, path, nil
	}
	file, err := securedir.CreateFile(output, serviceDirs())
	if err != nil {
		return nil, "", fmt.Errorf("create %s: %w", output, err)
	}
	return file, output, nil
}
