package ifapproval

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/foundation/pkg/ifpolicy"
)

func ownStore(t *testing.T) Store {
	t.Helper()
	return Own(filepath.Join(t.TempDir(), FileName))
}

func TestOwnStoreApprovesAndWithdraws(t *testing.T) {
	store := ownStore(t)
	if names, err := store.Approved(); err != nil || len(names) != 0 {
		t.Fatalf("a missing file approves %v (%v), want nothing", names, err)
	}
	for _, want := range []ifpolicy.Outcome{ifpolicy.Added, ifpolicy.Present} {
		got, err := store.Approve(t.Context(), "eth1")
		if err != nil || got != want {
			t.Fatalf("Approve = %s, %v; want %s", got, err, want)
		}
	}
	if ok, err := store.IsApproved("eth1"); err != nil || !ok {
		t.Fatalf("IsApproved(eth1) = %v, %v", ok, err)
	}
	if _, err := store.Remove("eth1"); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if _, err := store.Remove("eth1"); !errors.Is(err, ifpolicy.ErrAbsent) {
		t.Fatalf("second Remove: %v, want ErrAbsent", err)
	}
	if ok, _ := store.IsApproved("eth1"); ok {
		t.Fatal("eth1 is still approved after Remove")
	}
}

// A malformed file approves nothing rather than whatever lines parse.
func TestMalformedFileApprovesNothing(t *testing.T) {
	store := ownStore(t)
	if err := os.WriteFile(store.Path(), []byte("eth1\neth1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := store.IsApproved("eth1"); !errors.Is(err, ifpolicy.ErrMalformed) {
		t.Fatalf("IsApproved on a file listing eth1 twice: %v, want ErrMalformed", err)
	}
}

// A daemon that may not write the file asks the helper, and every answer
// other than a recorded approval is an error the API can name.
func TestApproveThroughHelper(t *testing.T) {
	foreign := newFile(filepath.Join(t.TempDir(), FileName), ifpolicy.TrustUID(uint32(os.Geteuid())+1))
	tests := []struct {
		name    string
		helper  sender
		want    ifpolicy.Outcome
		wantErr func(error) bool
	}{
		{
			name: "recorded",
			helper: func(context.Context, ifpolicy.Request[string]) (ifpolicy.Reply, error) {
				return ifpolicy.Reply{Verdict: ifpolicy.VerdictAdded}, nil
			},
			want: ifpolicy.Added,
		},
		{
			name:    "no helper",
			wantErr: func(err error) bool { return errors.Is(err, ErrNeedsOperator) },
		},
		{
			name: "helper not listening",
			helper: func(context.Context, ifpolicy.Request[string]) (ifpolicy.Reply, error) {
				return ifpolicy.Reply{}, ifpolicy.ErrUnavailable
			},
			wantErr: func(err error) bool { return errors.Is(err, ErrNeedsOperator) },
		},
		{
			name: "helper refused",
			helper: func(context.Context, ifpolicy.Request[string]) (ifpolicy.Reply, error) {
				return ifpolicy.Reply{Verdict: ifpolicy.VerdictNotFound, Message: "no such interface"}, nil
			},
			wantErr: func(err error) bool {
				refused, ok := errors.AsType[*RefusedError](err)
				return ok && refused.Reply.Verdict == ifpolicy.VerdictNotFound
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := Store{file: foreign, helper: tt.helper}
			got, err := store.Approve(t.Context(), "eth1")
			if tt.wantErr != nil {
				if !tt.wantErr(err) {
					t.Fatalf("Approve error = %v", err)
				}
				return
			}
			if err != nil || got != tt.want {
				t.Fatalf("Approve = %s, %v; want %s", got, err, tt.want)
			}
		})
	}
}

func TestCommandIsTheExactCommand(t *testing.T) {
	want := "sudo seed interface approve eth1"
	if runtime.GOOS == "windows" {
		want = "seed interface approve eth1"
	}
	if got := Command("eth1"); got != want {
		t.Fatalf("Command = %q, want %q", got, want)
	}
	if hint := HelperHint(); (runtime.GOOS == "linux") != strings.Contains(hint, SocketUnit) {
		t.Fatalf("HelperHint = %q on %s", hint, runtime.GOOS)
	}
}

func TestDefaultPathIsTheOperatorsDirectory(t *testing.T) {
	want := map[string]string{
		"linux":  "/etc/seed-policy/interfaces",
		"darwin": "/usr/local/seed/interfaces",
	}[runtime.GOOS]
	if want != "" && DefaultPath() != want {
		t.Fatalf("DefaultPath = %q, want %q", DefaultPath(), want)
	}
	if Installed().Path() != DefaultPath() {
		t.Fatal("the installed store does not read DefaultPath")
	}
}
