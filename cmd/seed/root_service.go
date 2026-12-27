// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"

	"github.com/MustardSeedNetworks/roots/pkg/httpserver"
	"github.com/MustardSeedNetworks/roots/pkg/instance"
	"github.com/MustardSeedNetworks/roots/pkg/runas"

	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/paths"
)

// grantCapabilities is how a binary built from source gets the raw sockets that
// the packages set up, without running as root.
const grantCapabilities = "sudo setcap cap_net_raw,cap_net_admin=+ep ./seed"

// refuseRootService keeps root from running the daemon on files of an account
// that is not root. It comes before anything is created. A folder that root shares
// with everyone, such as a container's volume, is still root's: whoever starts the
// daemon there trusts all who can write to it, and is told so on warn.
func refuseRootService(state *cliState, configPath, certDir string, warn io.Writer) error {
	if os.Geteuid() != 0 {
		return nil
	}
	var check foreignCheck
	if err := check.everything(state, configPath, certDir); err != nil {
		return err
	}
	if check.shared != nil {
		_, _ = fmt.Fprintf(warn, "Warning: Seed runs as root here, so whoever can write to a folder it uses can act "+
			"as root through Seed (%v).\n", check.shared)
	}
	return nil
}

// foreignCheck looks at whose the daemon's files and folders are.
type foreignCheck struct {
	// shared names the first folder of root's that others can write.
	shared error
}

func (c *foreignCheck) everything(state *cliState, configPath, certDir string) error {
	// The config says where the rest is, so it comes first.
	if err := c.refuseFile(configPath); err != nil {
		return err
	}
	cfg, err := config.Load(configPath)
	if err != nil {
		return fmt.Errorf("load config %s: %w", configPath, err)
	}
	folders, files := daemonPaths(state, cfg, configPath, certDir)
	for _, folder := range folders {
		if err = c.refuse(folder); err != nil {
			if byDefault, absErr := filepath.Abs(paths.DefaultCertDir); absErr == nil && folder == byDefault {
				return fmt.Errorf("%w Without --cert-dir the certificate is kept in the working directory", err)
			}
			return err
		}
	}
	for _, file := range files {
		if err = c.refuseFile(file); err != nil {
			return err
		}
	}
	return c.refuseHome()
}

// daemonPaths is every place outside root's home that the daemon takes from its
// flags, environment, config and defaults. TestDaemonPathsNameEverySource fails
// when a source is added.
func daemonPaths(state *cliState, cfg *config.Config, configPath, certDir string) ([]string, []string) {
	l := layoutFor(cfg, configPath, "")
	folders := []string{
		firstSet(state.dataDir, paths.Resolve(paths.ModeAuto).DataDir),
		licenseDir(),
	}
	files := []string{
		filepath.Join(l.lockDir(), instance.LockFileName), l.credentialKeyPath(),
		l.DBPath, l.LogFile, cfg.NetworkDiscovery.OUIFilePath, state.interfacePolicyFile,
		cfg.Server.CertFile, cfg.Server.KeyFile,
	}
	if cfg.Server.CertFile == "" || cfg.Server.KeyFile == "" {
		folders = append(folders, certDir)
		files = append(files, filepath.Join(certDir, httpserver.DefaultCertFileName),
			filepath.Join(certDir, httpserver.DefaultKeyFileName))
	}
	return folders, slices.DeleteFunc(files, func(file string) bool { return file == "" })
}

// licenseDir is the machine-wide license store, which root uses.
func licenseDir() string {
	if dir, installed := paths.ServiceConfigDir(); installed {
		return dir
	}
	return paths.Resolve(paths.ModeSystem).ConfigDir
}

// refuseHome refuses a home of another account, which sudo may keep: the
// daemon runs the iperf3 it unpacks below it.
func (c *foreignCheck) refuseHome() error {
	var dirs []string
	if dir, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, dir)
	}
	if dir, err := os.UserCacheDir(); err == nil {
		dirs = append(dirs, dir)
	}
	for _, dir := range dirs {
		if err := c.refuse(dir); err != nil {
			return fmt.Errorf("%w With sudo, `sudo -H` uses root's own home", err)
		}
	}
	return nil
}

// refuseFile looks at the folder first: that is what the administrator
// has to know, and whoever controls it controls the file.
func (c *foreignCheck) refuseFile(file string) error {
	if err := c.refuse(filepath.Dir(file)); err != nil {
		return err
	}
	return c.refuse(file)
}

func (c *foreignCheck) refuse(path string) error {
	account, err := runas.Controller(path)
	switch {
	case errors.Is(err, runas.ErrUnsafePath):
		if c.shared == nil {
			c.shared = err
		}
		return nil
	case err == nil && account == "":
		return nil
	case err != nil:
		return fmt.Errorf("see whose %s is: %w", path, err)
	}
	if absolute, absErr := filepath.Abs(path); absErr == nil {
		path = absolute
	}
	return fmt.Errorf("%s is under the control of another account (%s), so Seed does not use it as root. %s",
		path, account, waysOut(runtime.GOOS, account))
}

// waysOut is how to run Seed where root may not.
func waysOut(goos, account string) string {
	out := "Start " + serviceStartHint(goos) + ", or run this command as " + account
	if goos == "linux" {
		out += "; a binary you built yourself needs `" + grantCapabilities + "` once"
	}
	return out + "."
}
