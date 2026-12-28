//go:build windows

package main

import (
	"crypto/rand"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"golang.org/x/sys/windows"

	"github.com/MustardSeedNetworks/roots/pkg/runas"
	"github.com/MustardSeedNetworks/roots/pkg/securedir"
	"github.com/MustardSeedNetworks/roots/pkg/update"

	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/license"
	"github.com/MustardSeedNetworks/seed/internal/paths"
)

const (
	installerACL = "D:PAI(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)"
	usersRead    = "D:PAI(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;FRFX;;;BU)"
	usersWrite   = "D:PAI(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;FA;;;BU)"
)

func dirSDDL(t *testing.T, dir string) string {
	t.Helper()
	sd, err := windows.GetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT,
		windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatalf("read permissions of %s: %v", dir, err)
	}
	return sd.String()
}

// An update is refused where the service would not start afterwards, so both have
// to look at the same tree.
func TestUpdateVerifiesWhatTheServiceDoes(t *testing.T) {
	system := paths.Resolve(paths.ModeSystem)
	cli := updateCLI(layout{DBPath: filepath.Join(system.DataDir, "seed.db")}, io.Discard, io.Discard)
	if !slices.Equal(cli.ServiceDirs, []string{system.Root}) {
		t.Fatalf("the update looks at %v, the service at %s", cli.ServiceDirs, system.Root)
	}
}

// The task that finishes a cut-off update runs as SYSTEM, so an update of the
// service's data by an administrator must not give that administrator's account
// its files, wherever the service keeps them.
func TestAnUpdateOfTheServiceTrustsNoAccountOfItsOwn(t *testing.T) {
	system := paths.Resolve(paths.ModeSystem)
	own := t.TempDir()
	ownConfig, ownDB := filepath.Join(own, "seed.json"), filepath.Join(own, "data", "seed.db")
	config, db := system.ConfigFile, filepath.Join(system.DataDir, "seed.db")
	for name, tt := range map[string]struct {
		layout  layout
		account bool
	}{
		"the packaged folders":              {layout{ConfigPath: config, DBPath: db}, false},
		"its data elsewhere":                {layout{ConfigPath: config, DBPath: ownDB}, false},
		"another configuration on its data": {layout{ConfigPath: ownConfig, DBPath: db}, false},
		"a user's own":                      {layout{ConfigPath: ownConfig, DBPath: ownDB}, true},
	} {
		trusted := updateCLI(tt.layout, io.Discard, io.Discard).DataDirTrust.ExtraTrustedSIDs
		if (len(trusted) > 0) != tt.account {
			t.Errorf("%s: the update trusts %v", name, trusted)
		}
		if asked := tt.layout.dataTrust().ExtraTrustedSIDs; !slices.Equal(asked, trusted) {
			t.Errorf("%s: a command that looks for a cut-off update trusts %v, the update %v", name, asked, trusted)
		}
	}
}

func TestVerifyDataDirOnWindows(t *testing.T) {
	tests := []struct {
		name    string
		sddl    string
		wantErr bool
	}{
		{"the MSI descriptor", installerACL, false},
		{"users can write", usersWrite, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := privateTempDir(t)
			applyDACLForTest(t, dir, tt.sddl)
			err := verifyDataDir(dir, testDirOptions(t))
			if (err != nil) != tt.wantErr {
				t.Fatalf("verifyDataDir error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr && !errors.Is(err, securedir.ErrUnsafeAccess) {
				t.Errorf("error = %v, want ErrUnsafeAccess", err)
			}
		})
	}
}

// securedir judges who can change a tree, so a Users read grant passes Verify;
// the service closes reads by taking the tree over with Ensure at start.
func TestPrepareServiceDirsClosesAUsersReadGrant(t *testing.T) {
	opts := testDirOptions(t)
	sp := servicePathsUnder(privateTempDir(t))
	applyDACLForTest(t, sp.Root, usersRead)
	if !strings.Contains(dirSDDL(t, sp.Root), ";BU)") {
		t.Fatal("test setup: the Users entry was not applied")
	}

	if _, err := prepareServiceDirs(sp, opts); err != nil {
		t.Fatalf("prepareServiceDirs: %v", err)
	}
	if sddl := dirSDDL(t, sp.Root); strings.Contains(sddl, ";BU)") || !strings.Contains(sddl, "D:P") {
		t.Errorf("root still grants Users access or inherits: %s", sddl)
	}
}

// The key that the stored credentials are sealed with is a file like any other in the
// service's folder: whoever may read that folder may read it, until the service starts.
func TestPrepareServiceDirsClosesTheCredentialKey(t *testing.T) {
	sp := servicePathsUnder(privateTempDir(t))
	key := filepath.Join(sp.ConfigDir, "credential.key")
	makeKey := func() {
		var cfg config.Config
		if err := cfg.InitCredentialKeyring(sp.ConfigDir); err != nil {
			t.Fatal(err)
		}
	}
	applyDACLForTest(t, sp.Root, usersRead)
	if err := os.Mkdir(sp.ConfigDir, 0o700); err != nil {
		t.Fatal(err)
	}
	makeKey()
	if sddl := dirSDDL(t, key); !strings.Contains(sddl, ";BU)") {
		t.Fatalf("users could not read the key before, so this proves nothing: %s", sddl)
	}
	if _, err := prepareServiceDirs(sp, securedir.Options{}); err != nil {
		t.Fatal(err)
	}
	requireClosed(t, key)

	if err := os.Remove(key); err != nil {
		t.Fatal(err)
	}
	makeKey()
	requireClosed(t, key)
}

var granteePattern = regexp.MustCompile(`;;;([^;)]+)\)`)

// requireClosed: the access list of path names SYSTEM and Administrators only.
func requireClosed(t *testing.T, path string) {
	t.Helper()
	sddl := dirSDDL(t, path)
	var who []string
	for _, m := range granteePattern.FindAllStringSubmatch(sddl, -1) {
		who = append(who, m[1])
	}
	slices.Sort(who)
	if !slices.Equal(who, []string{"BA", "SY"}) {
		t.Errorf("SECURITY: %s is open to %v, want SYSTEM and Administrators only: %s", path, who, sddl)
	}
}

// A Users-writable directory under the root is content nobody vouched for:
// Ensure takes a tree over only when everything in it already passes, so the
// service refuses to start rather than adopting it.
func TestPrepareServiceDirsRefusesAWritableCertDir(t *testing.T) {
	opts := testDirOptions(t)
	sp := servicePathsUnder(privateTempDir(t))
	if _, err := prepareServiceDirs(sp, opts); err != nil {
		t.Fatal(err)
	}
	applyDACLForTest(t, sp.CertDir, usersWrite)

	if _, err := prepareServiceDirs(sp, opts); !errors.Is(err, securedir.ErrUnsafeAccess) {
		t.Fatalf("prepareServiceDirs error = %v, want ErrUnsafeAccess", err)
	}
}

// A license file that is open to the administrator who wrote it keeps the service
// from starting. The refusal, which goes to the event log, carries the command that
// repairs it. The service's own trust is what counts, so the tree is in %ProgramData%,
// below nobody's own folder.
func TestPrepareServiceDirsNamesTheRepair(t *testing.T) {
	if !windows.GetCurrentProcessToken().IsElevated() {
		t.Skip("the test process is not an elevated administrator")
	}
	if err := securedir.OwnFilesAsAdministrators(); err != nil { // as main does
		t.Fatal(err)
	}
	programData, err := windows.KnownFolderPath(windows.FOLDERID_ProgramData, 0)
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(programData, "seed-repair-"+rand.Text())
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	sp, err := prepareServiceDirs(servicePathsUnder(root), securedir.Options{})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(sp.ConfigDir, license.Policy().LicenseFileName)
	file, err := securedir.CreateFile(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = file.Close(); err != nil {
		t.Fatal(err)
	}

	_, err = prepareServiceDirs(sp, securedir.Options{})
	if !errors.Is(err, securedir.ErrUnsafeAccess) {
		t.Fatalf("prepareServiceDirs error = %v, want ErrUnsafeAccess", err)
	}
	_, command, found := strings.Cut(err.Error(), "then try again: ")
	if !found || !strings.Contains(command, path) {
		t.Fatalf("no command for %s in: %v", path, err)
	}
	if out, runErr := exec.CommandContext(
		t.Context(), "powershell", "-NoProfile", "-Command", command).CombinedOutput(); runErr != nil {
		t.Fatalf("%s: %v: %s", command, runErr, out)
	}
	if _, err = prepareServiceDirs(sp, securedir.Options{}); err != nil {
		t.Errorf("after %s: %v", command, err)
	}
}

// linkedInstall makes a folder, outside any user's own, and a junction to it that
// owner controls.
func linkedInstall(t *testing.T, owner string) string {
	t.Helper()
	if !update.Privileged() {
		t.Skip("needs an administrator to give a link to another account")
	}
	base := filepath.Join(os.Getenv("ProgramData"), "seed-test-"+rand.Text())
	if err := os.Mkdir(base, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(base) })
	moved, link := filepath.Join(base, "moved"), filepath.Join(base, "Seed")
	if err := os.Mkdir(moved, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"icacls", base, "/inheritance:r", "/grant", "*S-1-5-32-544:(OI)(CI)F", "*S-1-5-18:(OI)(CI)F"},
		{"icacls", base, "/setowner", "*S-1-5-32-544"},
		{"cmd", "/c", "mklink", "/J", link, moved},
		{"icacls", link, "/setowner", "*" + owner, "/L"},
	} {
		if out, runErr := exec.CommandContext(t.Context(), args[0], args[1:]...).CombinedOutput(); runErr != nil {
			t.Fatalf("%v: %v: %s", args, runErr, out)
		}
	}
	settings := []byte(`{"version":2,"database":{"path":"named.db"}}`)
	if err := os.WriteFile(filepath.Join(link, "seed.json"), settings, 0o600); err != nil {
		t.Fatal(err)
	}
	return link
}

func findBehind(t *testing.T, link string) foundInstall {
	t.Helper()
	cmd := &cobra.Command{}
	addWorkDirFlag(cmd)
	in, err := findInstall(&cliState{cfgFile: filepath.Join(link, "seed.json")}, cmd)
	if err != nil {
		t.Fatal(err)
	}
	return in
}

// An administrator can keep the data on another disk and leave a junction, which the
// service follows. The installer holds an uninstall back when `seed update
// --unfinished` cannot read the config there.
func TestCommandsReadTheInstallBehindAnAdministratorsLink(t *testing.T) {
	link := linkedInstall(t, "S-1-5-32-544")
	in := findBehind(t, link)
	if in.problem != nil || !in.databaseNamed || filepath.Base(in.DBPath) != "named.db" {
		t.Errorf("findInstall = %+v; want the database that the config names", in)
	}
	if cfg, whole := config.LoadPlaces(in.ConfigPath); !whole || cfg.Database.Path != "named.db" {
		t.Errorf("LoadPlaces = %q, %v", cfg.Database.Path, whole)
	}
	if _, found, err := redactedConfig(in.ConfigPath); err != nil || !found {
		t.Errorf("the support bundle has no config: %v, %v", found, err)
	}
	certFile, _ := writeFixtureCert(t)
	data, err := os.ReadFile(certFile)
	if err != nil {
		t.Fatal(err)
	}
	in.CertFile = filepath.Join(link, "server.crt")
	if err = os.WriteFile(in.CertFile, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err = in.trustDaemonCert(); err != nil {
		t.Errorf("trustDaemonCert: %v", err)
	}
	if _, err = in.servedPin(); err != nil {
		t.Errorf("servedPin: %v", err)
	}
	if _, err = config.ReadForCommand(filepath.Join(link, "absent"), 1); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a file that is not there: %v", err)
	}
}

func TestCommandsFollowNoLinkOfAnotherAccount(t *testing.T) {
	in := findBehind(t, linkedInstall(t, "S-1-5-32-545"))
	if !errors.Is(in.problem, runas.ErrNotServiceFile) || in.databaseNamed {
		t.Errorf("findInstall = %+v; want the link refused", in)
	}
}

// Another way to write the service's configuration does not get a command past the
// checks of the service's folders.
func TestTheGuardsKnowTheServicesConfigByEveryName(t *testing.T) {
	opts := testDirOptions(t)
	base := privateTempDir(t)
	system := servicePathsUnder(filepath.Join(base, "service"))
	if _, err := prepareServiceDirs(system, opts); err != nil {
		t.Fatal(err)
	}
	applyDACLForTest(t, system.LogDir, usersWrite)
	link := filepath.Join(base, "link")
	if out, err := exec.CommandContext(t.Context(), "cmd", "/c", "mklink", "/J", link, system.ConfigDir).
		CombinedOutput(); err != nil {
		t.Fatalf("mklink: %v: %s", err, out)
	}
	check := func(when string) {
		for _, name := range []string{
			system.ConfigFile, strings.ToUpper(system.ConfigFile), `\\?\` + system.ConfigFile,
			filepath.Join(link, filepath.Base(system.ConfigFile)),
		} {
			if err := checkElevation(name, system.ConfigFile, false); err == nil {
				t.Errorf("%s, %s: no elevation asked", when, name)
			}
			if err := checkSystemTree(name, system, opts); !errors.Is(err, securedir.ErrUnsafeAccess) {
				t.Errorf("%s, %s: checkSystemTree = %v, want ErrUnsafeAccess", when, name, err)
			}
		}
	}
	check("before the first start")
	if err := os.WriteFile(system.ConfigFile, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	check("with a configuration")
}

// A restore gives the TLS key the access that the daemon asks for.
func TestARestoredKeyTrustsWhatTheServiceDoes(t *testing.T) {
	system := paths.Resolve(paths.ModeSystem)
	own := t.TempDir()
	ownConfig, ownKey := filepath.Join(own, "seed.json"), filepath.Join(own, "certs", "key.pem")
	serviceKey := filepath.Join(system.CertDir, "key.pem")
	for name, tt := range map[string]struct {
		layout  layout
		account bool
	}{
		"the service's":                    {layout{ConfigPath: system.ConfigFile, KeyFile: serviceKey}, false},
		"its key elsewhere":                {layout{ConfigPath: system.ConfigFile, KeyFile: ownKey}, false},
		"another configuration on its key": {layout{ConfigPath: ownConfig, KeyFile: serviceKey}, false},
		"a user's own":                     {layout{ConfigPath: ownConfig, KeyFile: ownKey}, true},
	} {
		if got := tt.layout.keyTrust().ExtraTrustedSIDs; (len(got) > 0) != tt.account {
			t.Errorf("%s: the key trusts %v", name, got)
		}
	}
}
