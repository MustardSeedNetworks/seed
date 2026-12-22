// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/MustardSeedNetworks/roots/pkg/update"

	"github.com/MustardSeedNetworks/seed/internal/config"
)

// restorePaths is whose file locations a restore keeps when the backup's config
// and this machine's name different ones.
type restorePaths string

const (
	restorePathsUnset   restorePaths = ""
	restorePathsBackup  restorePaths = "backup"
	restorePathsMachine restorePaths = "machine"

	restorePathsFlag = "paths"
)

func (r restorePaths) validate() error {
	switch r {
	case restorePathsUnset, restorePathsBackup, restorePathsMachine:
		return nil
	default:
		return fmt.Errorf("--%s must be %q or %q, not %q", restorePathsFlag, restorePathsBackup, restorePathsMachine, r)
	}
}

// useBackupConfig settles where the files go. The restored config is what Seed
// reads from then on, so files put anywhere else would be lost to it. On a
// machine with no config the backup's decides; when both have one and they
// disagree, the administrator does.
func (p *restorePlan) useBackupConfig(path string, choice restorePaths) error {
	cfg, err := config.Load(path)
	if err != nil {
		return fmt.Errorf("the backup's config: %w; nothing was changed", err)
	}
	p.providers = signOnProviders(cfg)
	backup := layoutFor(cfg, p.from.ConfigPath, p.from.WorkDir)
	configured, err := fileExists(p.from.ConfigPath)
	if err != nil {
		return err
	}
	if !configured {
		p.from, p.to = backup, backup
		return nil
	}
	differences := p.from.differences(backup)
	switch {
	case len(differences) == 0:
		return nil
	case choice == restorePathsBackup:
		p.to = backup
		return nil
	case choice == restorePathsMachine:
		return p.keepMachinePaths(path)
	default:
		return fmt.Errorf(
			"the backup and this machine keep files in different places:\n%s\n"+
				"Run the command again with --%s %s to use the backup's, or --%s %s to keep this machine's. Nothing was changed",
			strings.Join(
				differences,
				"\n",
			),
			restorePathsFlag,
			restorePathsBackup,
			restorePathsFlag,
			restorePathsMachine,
		)
	}
}

// differences lists the files a restore writes that other keeps elsewhere.
func (l layout) differences(other layout) []string {
	var list []string
	compare := func(what, here, there string) {
		if here != there {
			list = append(list, fmt.Sprintf("  %s: %s in the backup, %s here", what, there, here))
		}
	}
	compare("database", l.DBPath, other.DBPath)
	if !l.TLSPairStays {
		compare("certificate", l.CertFile, other.CertFile)
		compare("certificate key", l.KeyFile, other.KeyFile)
	}
	return list
}

// keepMachinePaths installs the backup's config with this machine's locations.
// Everything else in it is left as the backup has it.
func (p *restorePlan) keepMachinePaths(path string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var doc map[string]any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err = decoder.Decode(&doc); err != nil {
		return fmt.Errorf("the backup's config: %w; nothing was changed", err)
	}
	set := func(section, key, value string) {
		values, ok := doc[section].(map[string]any)
		if !ok {
			values = map[string]any{}
			doc[section] = values
		}
		values[key] = value
	}
	set("database", "path", p.from.DBPath)
	if !p.from.TLSPairStays {
		set("server", "cert_file", p.from.CertFile)
		set("server", "key_file", p.from.KeyFile)
	}
	if raw, err = json.MarshalIndent(doc, "", "  "); err != nil {
		return err
	}
	edited := path + ".edited"
	if err = os.WriteFile(edited, append(raw, '\n'), 0o600); err != nil {
		return err
	}
	p.configFrom = edited
	return nil
}

// makeDatabaseDir creates a missing directory for the database, owned like the
// config's, so the service can open what a restore run as root puts there.
func (p *restorePlan) makeDatabaseDir() error {
	if !p.hasDatabase {
		return nil
	}
	dir := filepath.Dir(p.to.DBPath)
	var missing []string
	for d := dir; ; d = filepath.Dir(d) {
		_, err := os.Stat(d)
		if err == nil {
			break
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		missing = append(missing, d)
	}
	if len(missing) == 0 {
		return nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	owner := filepath.Dir(p.to.ConfigPath)
	if known, err := fileExists(owner); err != nil || !known {
		return err
	}
	for _, d := range missing {
		if err := update.ShareWithDataDir(d, owner); err != nil {
			return err
		}
	}
	return nil
}
