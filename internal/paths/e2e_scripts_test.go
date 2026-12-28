//go:build !windows

package paths_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/paths"
)

const (
	repoRoot      = "../.."
	checkScript   = "e2e-check-no-install.sh"
	launchScript  = "e2e-seed.sh"
	refusedStatus = 3
)

// standInRepo is a checkout with the two scripts, where installed stands for
// /etc/seed, and a stand-in for seed that writes down how it was started.
func standInRepo(t *testing.T, installed string) string {
	t.Helper()
	repo := t.TempDir()
	if err := os.Mkdir(filepath.Join(repo, "scripts"), 0o700); err != nil {
		t.Fatal(err)
	}
	line := "installed=" + filepath.Dir(paths.SystemConfigFile) + "\n"
	for _, name := range []string{checkScript, launchScript} {
		script, err := os.ReadFile(filepath.Join(repoRoot, "scripts", name))
		if err != nil {
			t.Fatal(err)
		}
		text := string(script)
		if name != launchScript {
			if strings.Count(text, line) != 1 {
				t.Fatalf("%s does not look for %q, where Seed keeps an installed license", name, line)
			}
			text = strings.Replace(text, line, "installed='"+installed+"'\n", 1)
		}
		writeProgram(t, filepath.Join(repo, "scripts", name), text)
	}
	writeProgram(t, filepath.Join(repo, "seed"), "#!/bin/sh\n{ pwd; echo \"$@\"; env; } >\"$HOME/started\"\n")
	return repo
}

func writeProgram(t *testing.T, file, text string) {
	t.Helper()
	// A process that another test starts meanwhile would hold the file open for
	// writing, and Linux runs no such file ("text file busy").
	syscall.ForkLock.RLock()
	defer syscall.ForkLock.RUnlock()
	if err := os.WriteFile(file, []byte(text), 0o700); err != nil {
		t.Fatal(err)
	}
}

// The browser suites start trials, so the Seed they start must never reach the
// license of an installed one (D-SEED-389).
func TestE2ESeedStaysInItsOwnFolder(t *testing.T) {
	repo := standInRepo(t, filepath.Join(t.TempDir(), "none"))
	run := t.TempDir()
	elsewhere := t.TempDir()
	for _, name := range []string{
		"HOME", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME",
		"SEED_CONFIG_PATH", "INVOCATION_ID", "NOTIFY_SOCKET",
	} {
		t.Setenv(name, elsewhere)
	}

	cmd := exec.CommandContext(t.Context(), filepath.Join(repo, "scripts", launchScript), run, "license", "trial")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}

	started, err := os.ReadFile(filepath.Join(run, "started"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(started), "\n")
	if lines[0] != run || lines[1] != "license trial" {
		t.Errorf("started in %q with %q", lines[0], lines[1])
	}
	for _, line := range lines[2:] {
		if name, _, _ := strings.Cut(line, "="); strings.Contains(line, elsewhere) && name != "OLDPWD" {
			t.Errorf("%s still names a folder outside the run's own", name)
		}
	}
	if !slices.Contains(lines, "HOME="+run) {
		t.Error("HOME is not the run's own folder")
	}
}

func TestE2ESeedRefusesWhereSeedIsInstalled(t *testing.T) {
	t.Parallel()
	for name, install := range map[string]func(string) error{
		"a folder":              func(dir string) error { return os.Mkdir(dir, 0o700) },
		"one nobody may read":   func(dir string) error { return os.Mkdir(dir, 0) },
		"a link to nowhere":     func(dir string) error { return os.Symlink(dir+".gone", dir) },
		"a file in its place":   func(dir string) error { return os.WriteFile(dir, nil, 0o600) },
		"a link to such folder": linkToFolder,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			installed := filepath.Join(t.TempDir(), "seed")
			if err := install(installed); err != nil {
				t.Fatal(err)
			}
			run := t.TempDir()
			repo := standInRepo(t, installed)

			cmd := exec.CommandContext(
				t.Context(),
				filepath.Join(repo, "scripts", launchScript),
				run,
				"license",
				"trial",
			)
			out, err := cmd.CombinedOutput()

			exit, refused := errors.AsType[*exec.ExitError](err)
			if !refused || exit.ExitCode() != refusedStatus {
				t.Errorf("ended with %v, want status %d", err, refusedStatus)
			}
			if !strings.Contains(string(out), installed+" exists") {
				t.Errorf("does not say why:\n%s", out)
			}
			if entries, readErr := os.ReadDir(run); readErr != nil || len(entries) != 0 {
				t.Errorf("seed was started: %v, %v", entries, readErr)
			}
		})
	}
}

func linkToFolder(dir string) error {
	if err := os.Mkdir(dir+".real", 0o700); err != nil {
		return err
	}
	return os.Symlink(dir+".real", dir)
}

// Every other script and test goes through the launcher. The two that need root start it
// themselves.
func TestOnlyTheLauncherStartsSeedForE2E(t *testing.T) {
	t.Parallel()
	asRoot := []string{"e2e-niac-link.sh", "e2e-niac-routed.sh"}
	starts := regexp.MustCompile(`(?m)^[^#\n]*(\$repo_dir/seed"|\./seed (license|--)|REPO, '(\./)?seed')`)

	var files []string
	for _, pattern := range []string{"scripts/*e2e*.sh", "ui/e2e/*.ts", "ui/e2e/*/*.ts", "ui/playwright*.ts"} {
		found, err := filepath.Glob(filepath.Join(repoRoot, pattern))
		if err != nil || len(found) == 0 {
			t.Fatalf("no file matches %s: %v", pattern, err)
		}
		files = append(files, found...)
	}
	for _, file := range files {
		text, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		first := starts.FindIndex(text)
		name := filepath.Base(file)
		switch {
		case name == launchScript:
			if first == nil {
				t.Errorf("%s no longer starts seed, or this test cannot tell", name)
			}
		case first != nil && !slices.Contains(asRoot, name):
			t.Errorf("%s starts seed itself; use scripts/%s", name, launchScript)
		}
	}
}
