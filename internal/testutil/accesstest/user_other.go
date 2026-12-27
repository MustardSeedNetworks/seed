//go:build !windows

package accesstest

import (
	"os"
	"testing"
)

func asUser(t *testing.T, run func()) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("needs an account that is not root")
	}
	run()
}
