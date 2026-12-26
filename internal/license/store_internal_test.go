// SPDX-License-Identifier: BUSL-1.1

package license

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	fnd "github.com/MustardSeedNetworks/roots/pkg/license"
)

// trialIn starts a trial in dir, the one license a test can hold without the
// production key.
func trialIn(t *testing.T, dir string) {
	t.Helper()
	mgr, err := NewManagerWithDir(dir)
	if err != nil {
		t.Fatalf("NewManagerWithDir: %v", err)
	}
	if res := mgr.StartTrial(); !res.Success {
		t.Fatalf("StartTrial: %s", res.Message)
	}
}

func damagedIn(t *testing.T, dir string) {
	t.Helper()
	if err := os.WriteFile(stateFile(dir), []byte("not a license"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func diagnose(t *testing.T, s Store) *Problem {
	t.Helper()
	mgr, err := NewManagerWithDir(s.dir)
	if err != nil {
		t.Fatalf("NewManagerWithDir: %v", err)
	}
	return s.Diagnose(mgr)
}

// TestDiagnoseNamesTheFileAndTheFix pins seed#4408: a license Seed does not use
// is reported with its file and the command that fixes it.
func TestDiagnoseNamesTheFileAndTheFix(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		current    func(*testing.T, string)
		former     func(*testing.T, string)
		wantReason string
		wantVerb   string
		inFormer   bool
	}{
		{name: "never licensed"},
		{name: "live license", current: trialIn},
		{name: "live license beside an old file", current: trialIn, former: trialIn},
		{
			name: "only an old file", former: trialIn,
			wantReason: ReasonMisplaced, wantVerb: "license move --from ", inFormer: true,
		},
		{
			name: "damaged license", current: damagedIn,
			wantReason: fnd.StatusMalformed.String(), wantVerb: "license " + verbActivate,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			s := Store{dir: t.TempDir(), former: []string{t.TempDir()}}
			if tc.current != nil {
				tc.current(t, s.dir)
			}
			if tc.former != nil {
				tc.former(t, s.former[0])
			}
			wantFile := stateFile(s.dir)
			if tc.inFormer {
				wantFile = stateFile(s.former[0])
			}
			checkProblem(t, diagnose(t, s), tc.wantReason, wantFile, tc.wantVerb)
		})
	}
}

func checkProblem(t *testing.T, p *Problem, reason, file, command string) {
	t.Helper()
	if reason == "" {
		if p != nil {
			t.Fatalf("problem = %+v, want none", p)
		}
		return
	}
	if p == nil || p.Reason != reason {
		t.Fatalf("problem = %+v, want reason %s", p, reason)
	}
	if p.File != file {
		t.Errorf("file = %s, want %s", p.File, file)
	}
	if !strings.Contains(p.Command, command) || !strings.Contains(p.NextStep(), p.Command) {
		t.Errorf("command %q, next step %q; want %q", p.Command, p.NextStep(), command)
	}
}

// TestMoveBringsAnOldLicenseIn covers `seed license move`, with the file found
// and with it named: the license works in the new place and the old file is gone.
func TestMoveBringsAnOldLicenseIn(t *testing.T) {
	t.Parallel()
	for _, named := range []bool{false, true} {
		old := t.TempDir()
		trialIn(t, old)
		s, from := Store{dir: t.TempDir(), former: []string{old}}, ""
		if named {
			s.former, from = nil, stateFile(old)
		}
		moved, err := s.Move(from)
		if err != nil {
			t.Fatalf("named %t: Move: %v", named, err)
		}
		if _, statErr := os.Stat(stateFile(old)); moved != stateFile(old) || !os.IsNotExist(statErr) {
			t.Errorf("named %t: moved %s, old file stat error %v", named, moved, statErr)
		}
		if p := diagnose(t, s); p != nil {
			t.Errorf("named %t: problem after the move: %+v", named, p)
		}
		if mgr, mgrErr := NewManagerWithDir(s.dir); mgrErr != nil || !mgr.IsActivated() {
			t.Errorf("named %t: the moved license is not in force (%v)", named, mgrErr)
		}
	}
}

// A copy that roots keeps when a key is entered over a license a newer version saved
// is no license: Seed neither reports nor moves it.
func TestAKeptCopyIsNoLicense(t *testing.T) {
	t.Parallel()
	s := Store{dir: t.TempDir(), former: []string{t.TempDir()}}
	keep := func(dir string) string {
		kept := stateFile(dir) + ".unread-20261226T101500Z"
		if err := os.WriteFile(kept, []byte("kept"), 0o600); err != nil {
			t.Fatal(err)
		}
		return kept
	}
	kept := keep(s.former[0])
	if p := diagnose(t, s); p != nil {
		t.Errorf("problem = %+v, want none", p)
	}
	for _, from := range []string{"", kept} {
		if _, err := s.Move(from); err == nil {
			t.Errorf("Move(%q) took the copy for a license", from)
		}
	}

	trialIn(t, s.former[0])
	if _, err := s.Move(""); err != nil {
		t.Fatal(err)
	}
	if entries, err := os.ReadDir(s.dir); err != nil || len(entries) != 1 {
		t.Errorf("in the store after the move: %v, %v; want the license alone", entries, err)
	}
}

func TestALicenseOfANewerVersion(t *testing.T) {
	t.Parallel()
	cause := &fnd.RejectError{Reason: fnd.ReasonNewerVersion, Message: "written by a newer version"}
	if got := unusableReason(fnd.StatusUnreadable, cause); got != ReasonNewerVersion {
		t.Errorf("reason %q", got)
	}
	p := &Problem{Reason: ReasonNewerVersion, Cause: errors.Join(errors.New("load"), cause)}
	if step := p.NextStep(); step != fnd.ReasonNewerVersion.Hint() {
		t.Errorf("next step %q", step)
	}
}

// TestMoveRefusalLosesNothing: a refused move leaves both places as they were.
func TestMoveRefusalLosesNothing(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		current func(*testing.T, string)
		old     func(*testing.T, string)
		want    string
	}{
		{"never over a license", trialIn, trialIn, "already holds a license"},
		{"never over a damaged license", damagedIn, trialIn, "already holds a license"},
		{"a damaged file", nil, damagedIn, "cannot be moved"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			s := Store{dir: t.TempDir(), former: []string{t.TempDir()}}
			tc.old(t, s.former[0])
			if tc.current != nil {
				tc.current(t, s.dir)
			}
			before, _ := os.ReadFile(stateFile(s.dir))

			if _, err := s.Move(""); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
			if _, err := os.Stat(stateFile(s.former[0])); err != nil {
				t.Errorf("the old file is gone: %v", err)
			}
			if after, _ := os.ReadFile(stateFile(s.dir)); string(after) != string(before) {
				t.Error("the current license changed")
			}
		})
	}
}

func TestMoveWithNothingToMove(t *testing.T) {
	t.Parallel()
	if _, err := StoreAt(t.TempDir()).Move(""); err == nil || !strings.Contains(err.Error(), "no license file") {
		t.Fatalf("err = %v", err)
	}
}

func TestMoveRefusesAnotherFileName(t *testing.T) {
	t.Parallel()
	_, err := StoreAt(t.TempDir()).Move(filepath.Join(t.TempDir(), "seed.json"))
	if err == nil || !strings.Contains(err.Error(), "not a Seed license file") {
		t.Fatalf("err = %v", err)
	}
}

func TestFormerDirs(t *testing.T) {
	t.Parallel()
	home := filepath.Join(string(filepath.Separator), "var", "lib", "seed")
	want := filepath.Join(home, ".config", "seed")
	got := formerDirs(filepath.Join(string(filepath.Separator), "etc", "seed"), home, home, "")
	if len(got) != 1 || got[0] != want {
		t.Errorf("formerDirs = %v, want [%s]", got, want)
	}
	if same := formerDirs(want, home); len(same) != 0 {
		t.Errorf("the current directory is not a former one: %v", same)
	}
}

// TestCommandRunsAsTheStoreOwner: root may not write a service account's store
// (seed#4147), so the command names the account that may.
func TestCommandRunsAsTheStoreOwner(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("no sudo on Windows")
	}
	dir := t.TempDir()
	owner, err := DirOwner(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := "sudo -u " + owner.Name + " seed license status"
	if owner.UID == 0 {
		want = "sudo seed license status"
	}
	if got := (Store{dir: dir, system: true}).command(verbStatus); got != want {
		t.Errorf("machine-wide store: %q, want %q", got, want)
	}
	if got := StoreAt(dir).command(verbStatus); got != "seed license status" {
		t.Errorf("per-user store: %q", got)
	}
}
