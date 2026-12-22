// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"errors"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/license"
)

// TestCheckLicenseWriter pins seed#4147's write rule: only the
// account a service runs as writes its license state, and anyone else is told
// the command that works instead.
func TestCheckLicenseWriter(t *testing.T) {
	t.Parallel()

	seedOwner := license.Owner{UID: 997, Name: "seed"}
	tests := []struct {
		name  string
		euid  int
		owner license.Owner
		want  string
	}{
		{
			name: "root on a service run as seed", euid: 0, owner: seedOwner,
			want: "sudo -u seed seed license activate -k <KEY>",
		},
		{
			name: "another account on a service run as seed", euid: 1000, owner: seedOwner,
			want: "sudo -u seed seed license activate -k <KEY>",
		},
		{
			name: "another account on a service run as root", euid: 501, owner: license.Owner{UID: 0, Name: "root"},
			want: "sudo seed license activate -k <KEY>",
		},
		{name: "the service account itself", euid: 997, owner: seedOwner},
		{name: "root on a service run as root", euid: 0, owner: license.Owner{UID: 0, Name: "root"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := checkLicenseWriter(tc.euid, "/etc/seed", tc.owner, "activate -k <KEY>")
			if tc.want == "" {
				if err != nil {
					t.Fatalf("refused: %v", err)
				}
				return
			}
			if _, ok := errors.AsType[*serviceAccountRequiredError](err); !ok {
				t.Fatalf("err = %v, want serviceAccountRequiredError", err)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("message %q does not name %q", err, tc.want)
			}
			if got := exitCodeFor(err); got != exitRefused {
				t.Errorf("exit code = %d, want %d", got, exitRefused)
			}
		})
	}
}
