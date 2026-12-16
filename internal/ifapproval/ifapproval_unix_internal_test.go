//go:build unix

package ifapproval

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/MustardSeedNetworks/foundation/pkg/ifpolicy"
)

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
