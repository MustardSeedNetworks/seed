// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/httpserver"
	"github.com/MustardSeedNetworks/roots/pkg/instance"
	"github.com/MustardSeedNetworks/roots/pkg/securedir"
	"github.com/MustardSeedNetworks/roots/pkg/update"
	"github.com/spf13/cobra"

	"github.com/MustardSeedNetworks/seed/internal/api"
	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/fsutil"
	"github.com/MustardSeedNetworks/seed/internal/paths"
	"github.com/MustardSeedNetworks/seed/internal/support"
)

const (
	workDirFlag = "workdir"
	// daemonTimeout bounds the one request status makes to the daemon.
	daemonTimeout = 5 * time.Second
	// maxVersionBody bounds the /__version response read; it is a few hundred
	// bytes.
	maxVersionBody = 1 << 16
	loopbackHost   = "127.0.0.1"
)

// layout is where one seed install keeps its files, resolved the way the
// daemon resolves them. The daemon opens its log, database and certificates
// relative to its working directory, so every operations command resolves
// them against that same directory instead of guessing at /var/log/seed or
// wherever the config happens to sit.
type layout struct {
	ConfigPath string
	WorkDir    string
	LogFile    string
	DBPath     string
	CertFile   string
	KeyFile    string
	Port       int
}

// addWorkDirFlag registers --workdir on an operations command.
func addWorkDirFlag(cmd *cobra.Command) {
	cmd.Flags().String(workDirFlag, "",
		"directory the daemon runs in, which relative paths in the config resolve against "+
			"(default: the installed service's data directory)")
}

// resolveLayout reads the install's config, without creating or changing
// anything, and resolves the paths the daemon would use. A missing config file
// is not an error: it resolves the defaults a first run would use.
func resolveLayout(state *cliState, cmd *cobra.Command) (layout, error) {
	in, err := findInstall(state, cmd)
	if err == nil {
		err = in.problem
	}
	if err != nil {
		return layout{}, err
	}
	return in.layout, nil
}

// foundInstall is an install whose config may be unusable.
type foundInstall struct {
	layout

	// problem is why the config cannot be used. The layout then has what can
	// still be read from it, and the defaults.
	problem error
	// databaseNamed is false when the config has a problem and does not say
	// where the database is.
	databaseNamed bool
}

// findInstall is [resolveLayout] for a command that has to work although the
// config cannot be used.
func findInstall(state *cliState, cmd *cobra.Command) (foundInstall, error) {
	workDir, err := cmd.Flags().GetString(workDirFlag)
	if err != nil {
		return foundInstall{}, err
	}
	system := paths.Resolve(paths.ModeAuto)
	if workDir == "" {
		// The Windows service works in the root of its tree, so a relative
		// "data/seed.db" in its config is Root\data\seed.db, not under DataDir.
		workDir = firstSet(system.Root, system.DataDir)
	}
	configPath := paths.ResolveConfigPath(state.cfgFile, paths.ModeAuto)
	if err = requireElevation(configPath); err != nil {
		return foundInstall{}, err
	}
	in := foundInstall{databaseNamed: true}
	cfg, err := config.Load(configPath)
	if err != nil {
		in.problem = fmt.Errorf("load config %s: %w", configPath, err)
		cfg, in.databaseNamed = config.LoadPlaces(configPath)
	}
	in.layout = layoutFor(cfg, configPath, workDir)
	return in, nil
}

// layoutFor is where an install with this config keeps its files.
func layoutFor(cfg *config.Config, configPath, workDir string) layout {
	l := layout{
		ConfigPath: configPath, WorkDir: workDir, Port: cfg.Server.Port,
	}
	l.LogFile = l.resolve(firstSet(cfg.Logging.File, filepath.FromSlash(paths.DefaultLogFile)))
	l.DBPath = l.resolve(firstSet(cfg.Database.Path, filepath.FromSlash(paths.DefaultDatabaseFile)))
	l.CertFile = l.resolve(firstSet(cfg.Server.CertFile,
		filepath.Join(paths.DefaultCertDir, httpserver.DefaultCertFileName)))
	l.KeyFile = l.resolve(firstSet(cfg.Server.KeyFile,
		filepath.Join(paths.DefaultCertDir, httpserver.DefaultKeyFileName)))
	return l
}

func firstSet(value, fallback string) string {
	if value != "" {
		return value
	}
	return fallback
}

func (l layout) resolve(p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(l.WorkDir, p)
}

func (l layout) lockDir() string { return lockDir(l.ConfigPath) }

// dataTrust is whom an update trusts with the data directory and its own files
// beside it. Whatever looks for those files has to trust the same accounts.
func (l layout) dataTrust() securedir.Options {
	return paths.InstallTrust(l.ConfigPath, filepath.Dir(l.DBPath))
}

func (l layout) credentialKeyPath() string {
	return filepath.Join(filepath.Dir(l.ConfigPath), config.KeyringFileName)
}

// probe reports whether seed serve holds this install's instance lock. Unlike
// the write-refusing guards, which fail open, a command about to read or
// replace the install's state fails closed: a probe that cannot be read is an
// error, because "I could not tell" must not read as "nothing is running".
func (l layout) probe() (instance.Info, bool, error) {
	info, held, err := instance.Probe(l.lockDir())
	if err != nil {
		return instance.Info{}, false, fmt.Errorf("check whether seed serve is running on %s: %w", l.lockDir(), err)
	}
	return info, held, nil
}

// hold takes the install's instance lock, so that seed serve cannot start on
// files a command is reading or replacing. The caller releases it. A machine
// without the config's directory has no install to hold.
func (l layout) hold(instead string) (func(), error) {
	// First, because it names a running daemon even where the lock file may not
	// be written.
	if err := l.refuseWhileRunning(instead); err != nil {
		return nil, err
	}
	if exists, err := fileExists(l.lockDir()); err != nil || !exists {
		return func() {}, err
	}
	lock, err := instance.Acquire(l.lockDir())
	if held, ok := errors.AsType[*instance.HeldError](err); ok {
		return nil, &daemonRunningError{
			dir: l.lockDir(), info: instance.Info{PID: held.PID, Port: held.Port}, instead: instead,
		}
	}
	if err != nil {
		return nil, fmt.Errorf("take the single-instance lock: %w", err)
	}
	return func() { _ = lock.Release() }, nil
}

// checkState refuses a data directory that an update was replacing when it was
// cut off. Everything that opens or creates data there asks first: entries may
// be missing, and the directory then looks like a new install.
func checkState(dbPath string) error {
	return update.CheckState(api.UpdateProduct(), filepath.Dir(dbPath))
}

// errUpdateUnfinished refuses a change that finishing an update would undo.
var errUpdateUnfinished = errors.New("an update was cut off before it was finished: run " +
	finishUpdateHint(runtime.GOOS) + " to finish it, then run this command again")

// finishUpdateHint is how an operator finishes an update by hand on goos.
func finishUpdateHint(goos string) string {
	if goos == windowsOS {
		return "`seed update` as administrator"
	}
	return "`sudo seed update`"
}

// checkSettled is for a command that changes the data. It also refuses while an
// update or rollback still has to be finished: that may put another copy of the
// data in place, and the change would be gone. The service does not ask this,
// because the update starts it to see whether it comes up.
func (l layout) checkSettled() error {
	if err := checkState(l.DBPath); err != nil {
		return err
	}
	if update.Unfinished(api.UpdateProduct(), filepath.Dir(l.DBPath), l.dataTrust()) {
		return errUpdateUnfinished
	}
	return nil
}

// refuseWhileRunning returns a *daemonRunningError when seed serve holds the
// install, and an error when that cannot be determined.
func (l layout) refuseWhileRunning(instead string) error {
	info, held, err := l.probe()
	if err != nil {
		return err
	}
	if held {
		return &daemonRunningError{dir: l.lockDir(), info: info, instead: instead}
	}
	return nil
}

// keyTrust is the trust the daemon checks its TLS key with. The Windows service
// accepts SYSTEM and Administrators alone, so an administrator restoring the
// installed tree must not add their own account;
// any other install is the account's that runs it.
func (l layout) keyTrust() securedir.Options {
	return paths.InstallTrust(l.ConfigPath, filepath.Dir(l.KeyFile))
}

// missingHalf names the file that is missing when the install has only one of
// its TLS certificate and key, and is empty otherwise.
func (l layout) missingHalf() (string, error) {
	cert, certErr := fileExists(l.CertFile)
	key, keyErr := fileExists(l.KeyFile)
	switch {
	case certErr != nil || keyErr != nil:
		return "", errors.Join(certErr, keyErr)
	case cert && !key:
		return l.KeyFile, nil
	case key && !cert:
		return l.CertFile, nil
	default:
		return "", nil
	}
}

// stateMembers lists the install's files that exist, as backup entries. Half a
// TLS pair is left out: a restore refuses it, and the daemon cannot use it.
func (l layout) stateMembers() ([]support.Member, error) {
	// On Windows even looking at the service's TLS key takes the backup
	// privilege.
	if err := securedir.EnableBackupPrivileges(); err != nil {
		return nil, err
	}
	candidates := []support.Member{
		{Entry: support.EntryConfig, Path: l.ConfigPath},
		{Entry: support.EntryKeyring, Path: l.credentialKeyPath()},
		{Entry: support.EntryDatabase, Path: l.DBPath},
		{Entry: support.EntryDatabaseWAL, Path: l.DBPath + "-wal"},
		{Entry: support.EntryDatabaseSHM, Path: l.DBPath + "-shm"},
	}
	missing, err := l.missingHalf()
	if err != nil {
		return nil, err
	}
	if missing == "" {
		candidates = append(candidates,
			support.Member{Entry: support.EntryCertificate, Path: l.CertFile},
			support.Member{Entry: support.EntryKey, Path: l.KeyFile})
	}
	var members []support.Member
	for _, candidate := range candidates {
		exists, existsErr := fileExists(candidate.Path)
		if existsErr != nil {
			return nil, existsErr
		}
		if exists {
			members = append(members, candidate)
		}
	}
	return members, nil
}

// restoreTargets maps every archive entry to where it lands in this install.
func (l layout) restoreTargets() []support.Target {
	return []support.Target{
		{Entry: support.EntryConfig, Path: l.ConfigPath},
		{Entry: support.EntryKeyring, Path: l.credentialKeyPath()},
		{Entry: support.EntryDatabase, Path: l.DBPath},
		{Entry: support.EntryDatabaseWAL, Path: l.DBPath + "-wal", RemoveIfAbsent: true},
		{Entry: support.EntryDatabaseSHM, Path: l.DBPath + "-shm", RemoveIfAbsent: true},
		{Entry: support.EntryCertificate, Path: l.CertFile},
		{Entry: support.EntryKey, Path: l.KeyFile},
	}
}

// fileExists reports whether p names something, resolving it through an
// [os.Root] on its directory like every other operator-supplied path here.
func fileExists(p string) (bool, error) {
	root, base, err := fsutil.RootAt(p)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer func() { _ = root.Close() }()
	if _, statErr := root.Stat(base); statErr != nil {
		if errors.Is(statErr, os.ErrNotExist) {
			return false, nil
		}
		return false, statErr
	}
	return true, nil
}

// daemonStatus is what `status` reports and the support bundle records about
// the daemon: whether it holds the instance lock, and what its unauthenticated
// /__version said.
type daemonStatus struct {
	Running        bool   `json:"running"`
	PID            int    `json:"pid,omitempty"`
	Port           int    `json:"port,omitempty"`
	Version        string `json:"version,omitempty"`
	Commit         string `json:"commit,omitempty"`
	BuildTime      string `json:"buildTime,omitempty"`
	ReleaseTrain   string `json:"releaseTrain,omitempty"`
	UIBuildHash    string `json:"uiBuildHash,omitempty"`
	TLSFingerprint string `json:"tlsFingerprint,omitempty"`
	Error          string `json:"error,omitempty"`
	// Starting is what the daemon is doing before it listens.
	Starting string `json:"starting,omitempty"`
}

// queryDaemon asks the install's daemon what it is. The instance lock is the
// authority on whether one is running; /__version is how the daemon proves it
// is serving. A held lock whose daemon does not answer is reported as running
// with the error, because the process exists and is not healthy. One that says
// it is still starting is not asked: it does not listen yet.
func (l layout) queryDaemon(ctx context.Context) (daemonStatus, error) {
	info, held, err := l.probe()
	if err != nil {
		return daemonStatus{}, err
	}
	if !held {
		return daemonStatus{Error: l.puttingBack()}, nil
	}
	status := daemonStatus{Running: true, PID: info.PID, Port: info.Port}
	if info.Port == 0 && info.Starting.Step != "" {
		status.Starting = info.Starting.String()
		return status, nil
	}
	if status.Port == 0 {
		status.Port = l.Port
	}
	l.askDaemon(ctx, &status)
	return status, nil
}

// puttingBack says that an update or a rollback is putting an earlier release back,
// or waits for another program to end, which keeps the service down. It is empty
// otherwise, and when this account may not read the outcome.
func (l layout) puttingBack() string {
	last, _, err := update.LoadStatus(filepath.Dir(l.DBPath))
	if err != nil {
		return ""
	}
	if why, waits := last.Waiting(); waits {
		return why
	}
	version, back := last.PuttingBack()
	if !back {
		return ""
	}
	return fmt.Sprintf("Seed %s is being put back. The service is down meanwhile, for minutes if there is much data. "+
		"If that was cut short, %s finishes it.", version, finishUpdateHint(runtime.GOOS))
}

// askDaemon fills status from the daemon's /__version, or records why it
// could not.
func (l layout) askDaemon(ctx context.Context, status *daemonStatus) {
	build, err := l.fetchVersion(ctx, status.Port)
	if err != nil {
		status.Error = err.Error()
		return
	}
	status.Version = build.Version
	status.Commit = build.Commit
	status.BuildTime = build.BuildTime
	status.ReleaseTrain = build.ReleaseTrain
	status.UIBuildHash = build.UIBuildHash
	status.TLSFingerprint = build.TLSFingerprint
}

func (l layout) fetchVersion(ctx context.Context, port int) (api.BuildVersionResponse, error) {
	var build api.BuildVersionResponse
	tlsConfig, err := l.trustDaemonCert()
	if err != nil {
		return build, err
	}
	client := &http.Client{
		Timeout:   daemonTimeout,
		Transport: &http.Transport{TLSClientConfig: tlsConfig},
	}
	defer client.CloseIdleConnections()

	target := "https://" + net.JoinHostPort(loopbackHost, strconv.Itoa(port)) + "/__version"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, http.NoBody)
	if err != nil {
		return build, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return build, fmt.Errorf("the daemon did not answer on port %d: %w", port, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return build, fmt.Errorf("the daemon answered /__version with %s", resp.Status)
	}
	if decodeErr := json.NewDecoder(io.LimitReader(resp.Body, maxVersionBody)).Decode(&build); decodeErr != nil {
		return build, fmt.Errorf("the daemon's /__version was not readable: %w", decodeErr)
	}
	return build, nil
}

// trustDaemonCert trusts the daemon's own certificate, read from the path the
// daemon serves it from, so the request is verified rather than sent with
// verification off. The daemon's default certificate is self-signed.
func (l layout) trustDaemonCert() (*tls.Config, error) {
	root, base, err := fsutil.RootAt(l.CertFile)
	if err != nil {
		return nil, fmt.Errorf("read the daemon certificate %s: %w", l.CertFile, err)
	}
	defer func() { _ = root.Close() }()
	data, err := root.ReadFile(base)
	if err != nil {
		return nil, fmt.Errorf("read the daemon certificate %s: %w", l.CertFile, err)
	}
	block, _ := pem.Decode(data)
	if block == nil {
		return nil, fmt.Errorf("%s holds no PEM certificate", l.CertFile)
	}
	leaf, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("parse the daemon certificate %s: %w", l.CertFile, err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(leaf)
	return &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: pool, ServerName: nameFor(leaf)}, nil
}

// nameFor picks the name to verify the loopback connection against: none when
// the certificate covers the loopback address, otherwise its first DNS name.
func nameFor(leaf *x509.Certificate) string {
	loopback := net.ParseIP(loopbackHost)
	for _, ip := range leaf.IPAddresses {
		if ip.Equal(loopback) {
			return ""
		}
	}
	if len(leaf.DNSNames) > 0 {
		return leaf.DNSNames[0]
	}
	return ""
}
