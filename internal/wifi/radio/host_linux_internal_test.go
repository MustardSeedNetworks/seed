//go:build linux

package radio

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestProcessesAreToldApart(t *testing.T) {
	var p processes
	self := p.Self()
	require.True(t, p.Running(self))
	pid, _, _ := strings.Cut(self, ":")
	require.False(t, p.Running(pid+":1"), "the number is in use again")

	gone := exec.CommandContext(t.Context(), "cat")
	input, err := gone.StdinPipe()
	require.NoError(t, err)
	require.NoError(t, gone.Start())
	name := processName(gone.Process.Pid)
	require.True(t, p.Running(name))
	require.NoError(t, input.Close())
	require.Eventually(t, func() bool { return !p.Running(name) }, 10*time.Second, time.Millisecond,
		"it has ended, and nobody waited for it yet")
	require.NoError(t, gone.Wait())
	require.False(t, p.Running(name))
	require.False(t, p.Running(""))
}

// Someone switches Wi-Fi off during a capture: nothing is owed then, and
// nothing of Seed's stays behind.
func TestGiveBackWhileTheRadioIsSwitchedOff(t *testing.T) {
	f := newFakeHost()
	r := f.radio()
	lent, err := r.Enable(t.Context(), "wlan0")
	require.NoError(t, err)
	f.off = syscall.ERFKILL
	require.NoError(t, lent.GiveBack())
	require.Len(t, f.ifaces, 2)

	require.Empty(t, r.Owed("wlan0"))
	f.up["wlan0"] = false
	_, err = r.Enable(t.Context(), "wlan0")
	require.ErrorIs(t, err, ErrSwitchedOff)
	require.Len(t, f.ifaces, 2)
}

func TestTheRadiosSwitches(t *testing.T) {
	for _, tt := range []struct {
		hard, soft string
		want       bool
	}{{"0", "0", false}, {"1", "0", true}, {"0", "1", true}} {
		phy := t.TempDir()
		require.NoError(t, os.Mkdir(filepath.Join(phy, "rfkill3"), 0o700))
		for name, state := range map[string]string{"hard": tt.hard, "soft": tt.soft, "hard_block_reasons": "1"} {
			require.NoError(t, os.WriteFile(filepath.Join(phy, "rfkill3", name), []byte(state+"\n"), 0o600))
		}
		require.Equal(t, tt.want, blocked(phy), "hard %s, soft %s", tt.hard, tt.soft)
	}
	require.False(t, blocked(t.TempDir()), "a radio without switches")
}
