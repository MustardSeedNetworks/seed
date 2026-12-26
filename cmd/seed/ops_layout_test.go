package main

import (
	"path/filepath"
	"testing"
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
	}
	if l != want {
		t.Errorf("layout = %+v\nwant     %+v", l, want)
	}
}

func TestFindInstallWithAConfigThatCannotBeUsed(t *testing.T) {
	const elsewhere = "/srv/seed/seed.db"
	for _, tc := range []struct {
		name, config string
		wantDB       string // empty for the default
	}{
		{name: "a misspelled setting", config: `{"loging": {}, "database": {"path": "` + elsewhere + `"}}`, wantDB: elsewhere},
		{
			name:   "a wrong type before it",
			config: `{"server": {"port": "x"}, "database": {"path": "` + elsewhere + `"}}`,
			wantDB: elsewhere,
		},
		{name: "the place itself misspelled", config: `{"databse": {"path": "` + elsewhere + `"}}`},
		{name: "the place of the wrong type", config: `{"database": {"path": 7}}`},
		{name: "not JSON", config: `{"database": {"path": "` + elsewhere + `"},}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := newOpsInstall(t, nil)
			in.writeFile(in.configPath, tc.config)
			state := newCLIState()
			initCommands(state)
			state.cfgFile = in.configPath
			cmd, _, err := state.rootCmd.Find([]string{"update"})
			if err != nil {
				t.Fatal(err)
			}
			if err = cmd.Flags().Set(workDirFlag, in.workDir); err != nil {
				t.Fatal(err)
			}
			got, err := findInstall(state, cmd)
			if err != nil || got.problem == nil {
				t.Fatalf("findInstall = %v, problem %v", err, got.problem)
			}
			want := layout{DBPath: tc.wantDB, WorkDir: in.workDir}
			want.DBPath = want.resolve(firstSet(tc.wantDB, filepath.Join("data", "seed.db")))
			if got.DBPath != want.DBPath || got.databaseNamed != (tc.wantDB != "") {
				t.Errorf("database = %s, named %v; want %s", got.DBPath, got.databaseNamed, want.DBPath)
			}
			if _, err = resolveLayout(state, cmd); err == nil {
				t.Error("the other commands accept the config")
			}
		})
	}
}

// Windows has no sudo: the hint there says to run the command as administrator.
func TestFinishUpdateHint(t *testing.T) {
	t.Parallel()
	for goos, want := range map[string]string{
		"linux":   "`sudo seed update`",
		"darwin":  "`sudo seed update`",
		"windows": "`seed update` as administrator",
	} {
		if got := finishUpdateHint(goos); got != want {
			t.Errorf("finishUpdateHint(%s) = %q, want %q", goos, got, want)
		}
	}
}
