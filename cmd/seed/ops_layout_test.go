package main

import (
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/support"
)

func TestResolveLayoutDefaults(t *testing.T) {
	in := newOpsInstall(t, func(doc map[string]any) {
		setPath(doc, "logging.file", "")
		setPath(doc, "server.cert_file", "")
		setPath(doc, "server.key_file", "")
		setPath(doc, "database.path", "")
	})
	state := newCLIState()
	initCommands(state)
	state.cfgFile = in.configPath
	cmd, _, err := state.rootCmd.Find([]string{"status"})
	if err != nil {
		t.Fatal(err)
	}
	if err = cmd.Flags().Set(workDirFlag, in.workDir); err != nil {
		t.Fatal(err)
	}
	l, err := resolveLayout(state, cmd)
	if err != nil {
		t.Fatalf("resolveLayout: %v", err)
	}
	want := layout{
		ConfigPath: in.configPath,
		WorkDir:    in.workDir,
		LogFile:    filepath.Join(in.workDir, "logs", "seed.log"),
		DBPath:     filepath.Join(in.workDir, "data", "seed.db"),
		CertFile:   filepath.Join(in.workDir, "certs", "server.crt"),
		KeyFile:    filepath.Join(in.workDir, "certs", "server.key"),
		Port:       l.Port,

		TLSPairStays: runtime.GOOS == "windows",
	}
	if l != want {
		t.Errorf("layout = %+v\nwant     %+v", l, want)
	}
}

// Where the TLS pair stays on the host, as on Windows, a backup leaves it out
// and a restore accepts an archive that carries one without writing it.
func TestLayoutKeepsTheTLSPairOnTheHost(t *testing.T) {
	in := newOpsInstall(t, nil)
	in.plant(in.fixtureFiles())
	l := layout{
		ConfigPath: in.configPath, WorkDir: in.workDir, DBPath: in.dbPath,
		CertFile: in.certFile, KeyFile: in.keyFile,
	}
	isTLS := func(entry string) bool { return entry == support.EntryCertificate || entry == support.EntryKey }
	for _, stays := range []bool{false, true} {
		l.TLSPairStays = stays
		members, err := l.stateMembers()
		if err != nil {
			t.Fatal(err)
		}
		if has := slices.ContainsFunc(members, func(m support.Member) bool { return isTLS(m.Entry) }); has == stays {
			t.Errorf("TLSPairStays %v: backup carries the pair = %v", stays, has)
		}
		for _, target := range l.restoreTargets() {
			if want := stays && isTLS(target.Entry); target.Skip != want {
				t.Errorf("TLSPairStays %v: %s Skip = %v, want %v", stays, target.Entry, target.Skip, want)
			}
		}
	}
}
