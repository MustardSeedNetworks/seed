//go:build linux

package radio

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/vishvananda/netlink"
	"golang.org/x/sys/unix"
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
	synctest.Test(t, func(t *testing.T) {
		f := newFakeHost()
		r := f.radio()
		lent, err := r.Enable(t.Context(), "wlan0")
		require.NoError(t, err)
		f.off = syscall.ERFKILL
		require.NoError(t, lent.GiveBack())
		require.Len(t, f.ifaces, 2)

		require.Empty(t, r.Owed("wlan0"))
		f.up["wlan0"] = false
		time.Sleep(restAfterGiveBack)
		_, err = r.Enable(t.Context(), "wlan0")
		require.ErrorIs(t, err, ErrSwitchedOff)
		require.Len(t, f.ifaces, 2)
	})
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

func TestWhatTheKernelCallsJoined(t *testing.T) {
	const up = unix.IFF_UP
	for name, tt := range map[string]struct {
		flags uint32
		state netlink.LinkOperState
		want  bool
	}{
		"no network":          {flags: up, state: netlink.OperDown},
		"switched off":        {state: netlink.OperDown},
		"accepted, no key":    {flags: up | unix.IFF_LOWER_UP | unix.IFF_DORMANT, state: netlink.OperDormant, want: true},
		"dormant, no carrier": {flags: up, state: netlink.OperDormant, want: true},
		"carrier only":        {flags: up | unix.IFF_LOWER_UP, state: netlink.OperUnknown, want: true},
		"on a network":        {flags: up | unix.IFF_LOWER_UP | unix.IFF_RUNNING, state: netlink.OperUp, want: true},
	} {
		require.Equal(t, tt.want, joined(tt.flags, tt.state), name)
	}
}

func TestWhatNetworkManagerCallsJoining(t *testing.T) {
	for state, want := range map[uint32]bool{0: false, 20: false, 30: false, 40: true, 100: true, 110: true, 120: false} {
		require.Equal(t, want, networkManagerJoins(state), "state %d", state)
	}
}
