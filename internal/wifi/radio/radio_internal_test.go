package radio

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/roots/pkg/nl80211"

	wificapture "github.com/MustardSeedNetworks/seed/internal/wifi/capture"
)

// fakeHost is a radio (wiphy 0) with wlan0 and a P2P device, and a second one
// (wiphy 1). steps lists every change in order; the change named by failOn
// fails, and from killAt on nothing is changed any more, as after a kill.
type fakeHost struct {
	ifaces  []nl80211.Interface
	p2p     []nl80211.P2PDevice
	running map[uint64]bool
	up      map[string]bool
	alias   map[string]string
	freqs   map[uint32][]uint32
	steps   []string
	failOn  string
	// failures is how often failOn fails, 0 for always.
	failures int
	killAt   int

	// cancelOn is the change during which cancel is called. Its answer stays
	// unread, so nothing more works on that connection.
	cancelOn string
	cancel   context.CancelFunc
	conn     int
	stale    int
	dead     bool // nl80211 does not answer

	// hangOn is a change that takes until its caller gives up.
	hangOn string
	// late is a change whose connection gives up a moment before its caller.
	late string
	// lost is a change that is made while its answer is lost.
	lost     string
	routes   []defaultRoute
	others   map[string]bool // the other processes
	noKeeper bool
	unread   bool  // the alias cannot be read
	off      error // why no link or P2P device comes up
	grouped  bool  // wlan0 is in a bond
	joined   bool  // wlan0 is on a network whenever it is up
	joining  bool  // NetworkManager is connecting wlan0 whenever it is up
	onLink   func()
}

var errStep = errors.New("step failed")

func newFakeHost() *fakeHost {
	return &fakeHost{
		ifaces: []nl80211.Interface{
			{Index: 2, Name: "wlan0", Type: nl80211.IfTypeStation},
			{Index: 3, Name: "wlan1", Wiphy: 1, Type: nl80211.IfTypeStation},
		},
		p2p:     []nl80211.P2PDevice{{ID: 7}, {ID: 1<<32 + 8, Wiphy: 1}},
		running: map[uint64]bool{7: true, 1<<32 + 8: true},
		up:      map[string]bool{"wlan0": true, "wlan1": true},
		stale:   -1,
		alias:   map[string]string{},
		freqs:   map[uint32][]uint32{0: {2412, 5180, 5260}, 1: {2437}},
	}
}

// radio is a Seed process of its own on this host.
func (f *fakeHost) radio() Radio {
	return Radio{
		open: func() (host, error) {
			if f.dead {
				return nil, errStep
			}
			f.conn++
			return f, nil
		},
		openLinks: func() (linkHost, error) { f.conn++; return f, nil },
		owed:      &ledger{},
	}
}

func (f *fakeHost) name(index uint32) string {
	i := slices.IndexFunc(f.ifaces, func(ifi nl80211.Interface) bool { return ifi.Index == index })
	if i < 0 {
		return ""
	}
	return f.ifaces[i].Name
}

func (*fakeHost) Self() string                        { return "100:5" }
func (f *fakeHost) Running(owner string) bool         { return f.others[owner] }
func (f *fakeHost) Defaults() ([]defaultRoute, error) { return f.routes, nil }

func (f *fakeHost) Managed(context.Context, nl80211.Interface) error {
	if f.noKeeper {
		return ErrUnmanaged
	}
	return nil
}

func (f *fakeHost) Joining(_ context.Context, ifi nl80211.Interface) (bool, error) {
	return f.joining && ifi.Name == "wlan0" && f.up["wlan0"], nil
}

func (f *fakeHost) step(name string, change func()) error {
	if f.killAt > 0 && len(f.steps) >= f.killAt {
		return errStep
	}
	if name == f.failOn || f.conn == f.stale {
		if f.failures--; f.failures == 0 {
			f.failOn = ""
		}
		return errStep
	}
	f.steps = append(f.steps, name)
	change()
	if name == f.lost {
		return syscall.EAGAIN
	}
	if name == f.cancelOn {
		f.cancel()
		f.stale = f.conn
		return context.Canceled
	}
	return nil
}

func (f *fakeHost) Interfaces(context.Context) ([]nl80211.Interface, error) {
	if f.conn == f.stale {
		return nil, errStep
	}
	return slices.Clone(f.ifaces), nil
}

func (f *fakeHost) P2PDevices(context.Context) ([]nl80211.P2PDevice, error) {
	return slices.Clone(f.p2p), nil
}

// StopP2PDevice and StartP2PDevice answer as the kernel does: a radio runs one
// of these devices at a time.
func (f *fakeHost) StopP2PDevice(ctx context.Context, dev nl80211.P2PDevice) error {
	if !f.running[dev.ID] {
		return syscall.ENETDOWN
	}
	name := fmt.Sprintf("pause %d", dev.ID)
	if name == f.hangOn {
		<-ctx.Done()
		return ctx.Err()
	}
	return f.step(name, func() { f.running[dev.ID] = false })
}

func (f *fakeHost) StartP2PDevice(ctx context.Context, dev nl80211.P2PDevice) error {
	name := fmt.Sprintf("resume %d", dev.ID)
	if name == f.hangOn {
		<-ctx.Done()
		return ctx.Err()
	}
	if f.off != nil {
		return f.off
	}
	for _, other := range f.p2p {
		if other.Wiphy == dev.Wiphy && other.ID != dev.ID && f.running[other.ID] {
			return syscall.EBUSY
		}
	}
	return f.step(name, func() { f.running[dev.ID] = true })
}

func (f *fakeHost) AddMonitor(_ context.Context, wiphy uint32, name string) (nl80211.Interface, error) {
	made := nl80211.Interface{Index: 9, Name: name, Wiphy: wiphy, Type: nl80211.IfTypeMonitor}
	return made, f.step("add "+name, func() { f.ifaces = append(f.ifaces, made) })
}

func (f *fakeHost) DeleteMonitor(_ context.Context, gone nl80211.Interface) error {
	return f.step("delete "+gone.Name, func() {
		f.ifaces = slices.DeleteFunc(f.ifaces, func(i nl80211.Interface) bool { return i == gone })
		delete(f.alias, MonitorName)
	})
}

func (f *fakeHost) Link(index uint32) (link, error) {
	if f.onLink != nil {
		defer f.onLink()
	}
	name := f.name(index)
	if name == "" || f.unread && name == MonitorName {
		return link{}, errStep
	}
	return link{
		up: f.up[name], alias: f.alias[name], grouped: f.grouped && name == "wlan0", switchedOff: f.off != nil,
		joined: f.joined && name == "wlan0" && f.up[name],
	}, nil
}

func (f *fakeHost) SetUp(index uint32, up bool) error {
	name := f.name(index)
	if name == "" {
		return errStep
	}
	if up && f.off != nil {
		return f.off
	}
	return f.step(fmt.Sprintf("%s up=%t", name, up), func() { f.up[name] = up })
}

func (f *fakeHost) SetAlias(index uint32, alias string) error {
	name := f.name(index)
	return f.step("mark "+name, func() { f.alias[name] = alias })
}

func (f *fakeHost) Frequencies(_ context.Context, wiphy uint32) ([]uint32, error) {
	return f.freqs[wiphy], nil
}

func (f *fakeHost) TuneMonitor(ctx context.Context, ifi nl80211.Interface, mhz uint32) error {
	name := fmt.Sprintf("tune %s %d", ifi.Name, mhz)
	if name == f.hangOn {
		<-ctx.Done()
		return ctx.Err()
	}
	if name == f.late {
		return os.ErrDeadlineExceeded
	}
	if f.up["wlan0"] || slices.ContainsFunc(f.p2p, func(dev nl80211.P2PDevice) bool {
		return dev.Wiphy == ifi.Wiphy && f.running[dev.ID]
	}) {
		return syscall.EBUSY
	}
	return f.step(name, func() {})
}

func (f *fakeHost) Close() error { return nil }

// requireGivenBack checks the host is as newFakeHost made it.
func (f *fakeHost) requireGivenBack(t *testing.T) {
	t.Helper()
	fresh := newFakeHost()
	require.Equal(t, fresh.ifaces, f.ifaces)
	require.Equal(t, fresh.running, f.running)
	require.True(t, f.up["wlan0"], "wlan0 is up again")
	require.True(t, f.up["wlan1"], "the other radio is untouched")
}

func TestEnableTakesTheRadioAndGivesItBack(t *testing.T) {
	f := newFakeHost()
	lent, err := f.radio().Enable(t.Context(), "wlan0")
	require.NoError(t, err)
	require.Equal(t, MonitorName, lent.Name())
	require.Equal(t, []string{
		"add seedmon0", "mark seedmon0", "wlan0 up=false", "pause 7", "seedmon0 up=true",
	}, f.steps)

	f.steps = nil
	require.NoError(t, lent.GiveBack())
	require.Equal(t, []string{"seedmon0 up=false", "resume 7", "wlan0 up=true", "delete seedmon0"}, f.steps)
	f.requireGivenBack(t)
}

// TestRestoreAfterAKill: whatever the last change of a killed Seed was,
// another process puts everything back. After the first, only the unmarked
// interface is there: see TestSomeoneElsesMonitorInterfaceStays.
func TestRestoreAfterAKill(t *testing.T) {
	for killAt := 2; killAt <= 5; killAt++ {
		t.Run(fmt.Sprintf("after change %d", killAt), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f := newFakeHost()
				f.killAt = killAt
				_, _ = f.radio().Enable(t.Context(), "wlan0")
				require.Len(t, f.steps, killAt)

				f.killAt = 0
				require.NoError(t, f.radio().Restore(t.Context()))
				f.requireGivenBack(t)
			})
		})
	}
}

func TestEnableGivesBackWhatItCouldNotTake(t *testing.T) {
	for _, step := range []string{"add seedmon0", "mark seedmon0", "wlan0 up=false", "pause 7", "seedmon0 up=true"} {
		t.Run(step, func(t *testing.T) {
			f := newFakeHost()
			f.failOn = step
			_, err := f.radio().Enable(t.Context(), "wlan0")
			require.ErrorIs(t, err, errStep)
			f.requireGivenBack(t)
			offNetwork := step == "pause 7" || step == "seedmon0 up=true"
			require.Equal(t, offNetwork, errors.Is(err, wificapture.ErrCutOff))
		})
	}
}

// The card may be down when the answer to that is lost.
func TestALostAnswerWhileTheCardGoesDown(t *testing.T) {
	f := newFakeHost()
	f.lost = "wlan0 up=false"
	_, err := f.radio().Enable(t.Context(), "wlan0")
	require.ErrorIs(t, err, wificapture.ErrCutOff)
	f.requireGivenBack(t)
}

// Nobody waits for a capture that comes back by itself, so an answer that never
// comes must not leave the card off its network.
func TestTheKernelDoesNotAnswer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFakeHost()
		f.hangOn = "pause 7"
		begun := time.Now()
		_, err := f.radio().Enable(t.Context(), "wlan0")
		require.ErrorIs(t, err, context.DeadlineExceeded)
		require.Equal(t, takeLimit, time.Since(begun))
		f.requireGivenBack(t)
	})
}

// The card's link comes up without nl80211.
func TestTheLinkComesUpWithoutTheDriver(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFakeHost()
		lent, err := f.radio().Enable(t.Context(), "wlan0")
		require.NoError(t, err)
		f.dead = true
		require.ErrorIs(t, lent.GiveBack(), wificapture.ErrNotGivenBack)
		require.True(t, f.up["wlan0"])
		f.dead = false
		require.NoError(t, lent.GiveBack())
		f.requireGivenBack(t)
	})
}

func TestEnableGivesBackAfterBeingCancelled(t *testing.T) {
	for _, step := range []string{"mark seedmon0", "wlan0 up=false", "pause 7", "seedmon0 up=true"} {
		t.Run(step, func(t *testing.T) {
			f := newFakeHost()
			ctx, cancel := context.WithCancel(t.Context())
			f.cancelOn, f.cancel = step, cancel
			_, err := f.radio().Enable(ctx, "wlan0")
			require.ErrorIs(t, err, context.Canceled)
			f.requireGivenBack(t)
		})
	}
}

// TestRestoreKeepsTheRecordWhenAStepFails: the next try still knows what is
// owed.
func TestRestoreKeepsTheRecordWhenAStepFails(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFakeHost()
		lent, err := f.radio().Enable(t.Context(), "wlan0")
		require.NoError(t, err)
		f.failOn = "resume 7"
		err = lent.GiveBack()
		require.ErrorIs(t, err, errStep)
		require.ErrorIs(t, err, wificapture.ErrNotGivenBack)
		require.ErrorContains(t, err, RestoreCommand)
		require.True(t, f.up["wlan0"], "Wi-Fi comes back even so")

		f.failOn = ""
		require.NoError(t, f.radio().Restore(t.Context()))
		f.requireGivenBack(t)
	})
}

// A step that hangs is given up on, and the card's link comes up even so.
func TestGiveBackDoesNotWaitForAStepThatHangs(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFakeHost()
		lent, err := f.radio().Enable(t.Context(), "wlan0")
		require.NoError(t, err)
		f.hangOn = "resume 7"
		begun := time.Now()
		require.ErrorIs(t, lent.GiveBack(), context.DeadlineExceeded)
		require.True(t, f.up["wlan0"])
		require.LessOrEqual(t, time.Since(begun), retryWithin+retryPause+stepLimit)
	})
}

func TestGiveBackTriesAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFakeHost()
		lent, err := f.radio().Enable(t.Context(), "wlan0")
		require.NoError(t, err)
		f.failOn = "wlan0 up=true"
		f.failures = 1
		require.NoError(t, lent.GiveBack())
		f.requireGivenBack(t)
	})
}

// The Seed that took the radio gives it back from memory when the record is
// gone, and a later capture finds the card up.
func TestGiveBackWithoutTheRecord(t *testing.T) {
	for name, lose := range map[string]func(*fakeHost){
		"interface deleted": func(f *fakeHost) {
			f.ifaces = f.ifaces[:2]
			delete(f.alias, MonitorName)
		},
		"alias changed":    func(f *fakeHost) { f.alias[MonitorName] = "lab capture" },
		"alias emptied":    func(f *fakeHost) { f.alias[MonitorName] = "" },
		"alias unreadable": func(f *fakeHost) { f.unread = true },
	} {
		t.Run(name, func(t *testing.T) {
			f := newFakeHost()
			r := f.radio()
			lent, err := r.Enable(t.Context(), "wlan0")
			require.NoError(t, err)
			require.Equal(t, RestoreCommand, r.Owed("wlan0"))
			lose(f)
			require.NotEmpty(t, r.Owed("wlan0"), "the card is still off its network")

			require.NoError(t, lent.GiveBack())
			delete(f.alias, MonitorName)
			f.requireGivenBack(t)
			require.Empty(t, r.Owed("wlan0"))
		})
	}
}

// Without the record, only a link command can bring the card back by hand.
func TestTheCommandByHandWithoutTheRecord(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFakeHost()
		r := f.radio()
		lent, err := r.Enable(t.Context(), "wlan0")
		require.NoError(t, err)
		require.Equal(t, RestoreCommand, r.Owed("wlan0"))
		f.ifaces = f.ifaces[:2]
		f.failOn = "wlan0 up=true"
		require.ErrorContains(t, lent.GiveBack(), "sudo ip link set dev wlan0 up")
		require.Equal(t, "sudo ip link set dev wlan0 up", r.Owed("wlan0"))

		f.up["wlan0"] = true // the operator ran it
		require.Empty(t, r.Owed("wlan0"))
	})
}

// A name may hold what a shell acts on, and the operator pastes the command.
func TestTheCommandQuotesTheName(t *testing.T) {
	require.Equal(t, "sudo ip link set dev 'a;reboot' up", UpCommand("a;reboot"))
	require.Equal(t, `sudo ip link set dev 'a'\''$(x)' up`, UpCommand("a'$(x)"))
}

// Nothing was taken, so there is nothing to put back by hand.
func TestEnableOnAHostWhoseRadiosCannotBeRead(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := Radio{open: func() (host, error) { return nil, errStep }, owed: &ledger{}}
		_, err := r.Enable(t.Context(), "wlan0")
		require.ErrorIs(t, err, errStep)
		require.NotErrorIs(t, err, wificapture.ErrNotGivenBack)
	})
}

// A network service that crashed leaves a stopped P2P device beside the one of
// its successor. The stopped one is not owed, also after a kill at any change.
func TestAStoppedP2PDeviceStaysStopped(t *testing.T) {
	leftover := nl80211.P2PDevice{ID: 6, Wiphy: 0}
	for _, order := range []string{"before", "after"} {
		for _, killAt := range []int{0, 2, 3, 4, 5, 6, 7} {
			t.Run(fmt.Sprintf("%s the running one, killed after change %d", order, killAt), func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					f := newFakeHost()
					if order == "before" {
						f.p2p = append([]nl80211.P2PDevice{leftover}, f.p2p...)
					} else {
						f.p2p = append(f.p2p, leftover)
					}
					f.killAt = killAt
					_, err := f.radio().Enable(t.Context(), "wlan0")
					if killAt == 0 {
						require.NoError(t, err)
					}

					f.killAt = 0
					require.NoError(t, f.radio().Restore(t.Context()))
					require.False(t, f.running[leftover.ID])
					require.True(t, f.running[7])
					require.True(t, f.up["wlan0"])
					require.Len(t, f.ifaces, 2)
				})
			})
		}
	}
}

// A killed Seed's capture lost its record. The next Seed names the command,
// refuses a new start, and brings the card up when it is asked to.
func TestAfterAKillWithoutTheRecord(t *testing.T) {
	for name, lose := range map[string]func(*fakeHost){
		"no seedmon0":           func(f *fakeHost) { f.ifaces = f.ifaces[:2] },
		"someone else's":        func(f *fakeHost) { f.alias[MonitorName] = "lab capture" },
		"one without any alias": func(f *fakeHost) { f.alias[MonitorName] = "" },
	} {
		t.Run(name, func(t *testing.T) {
			f := newFakeHost()
			require.Empty(t, f.radio().Owed("wlan0"), "the card is up")
			_, err := f.radio().Enable(t.Context(), "wlan0")
			require.NoError(t, err)
			lose(f)

			r := f.radio()
			require.Equal(t, "sudo ip link set dev wlan0 up", r.Owed("wlan0"))
			f.steps = nil
			_, err = r.Enable(t.Context(), "wlan0")
			require.Error(t, err)
			require.Empty(t, f.steps)
			if name == "no seedmon0" {
				require.ErrorIs(t, err, ErrDown)
				require.ErrorContains(t, err, "sudo ip link set dev wlan0 up")
			}

			require.NoError(t, r.PutBack(t.Context(), "wlan0"))
			require.Equal(t, []string{"wlan0 up=true"}, f.steps)
			require.Empty(t, r.Owed("wlan0"))
		})
	}
}

// PutBack repeats a give-back that failed.
func TestPutBackAfterAFailedGiveBack(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFakeHost()
		r := f.radio()
		lent, err := r.Enable(t.Context(), "wlan0")
		require.NoError(t, err)
		f.failOn = "wlan0 up=true"
		require.Error(t, lent.GiveBack())
		require.ErrorIs(t, r.PutBack(t.Context(), "wlan0"), wificapture.ErrNotGivenBack)
		f.failOn = ""
		require.NoError(t, r.PutBack(t.Context(), "wlan0"))
		f.requireGivenBack(t)
	})
}

// The card is found by its index, whatever it is called by then.
func TestGiveBackACardThatWasRenamed(t *testing.T) {
	f := newFakeHost()
	_, err := f.radio().Enable(t.Context(), "wlan0")
	require.NoError(t, err)
	f.ifaces[0].Name = "wifi0"
	require.NoError(t, f.radio().Restore(t.Context()))
	require.True(t, f.up["wifi0"])
	require.Len(t, f.ifaces, 2)
}

func TestGiveBackACardThatWasPulledOut(t *testing.T) {
	f := newFakeHost()
	lent, err := f.radio().Enable(t.Context(), "wlan0")
	require.NoError(t, err)
	f.ifaces, f.p2p = f.ifaces[1:2], nil
	require.NoError(t, lent.GiveBack())
}

// A second Seed, started by hand with a configuration of its own, leaves the
// first one's capture alone.
func TestARunningSeedKeepsItsCapture(t *testing.T) {
	f := newFakeHost()
	_, err := f.radio().Enable(t.Context(), "wlan0")
	require.NoError(t, err)
	f.alias[MonitorName] = strings.Replace(f.alias[MonitorName], "owner=100:5", "owner=200:9", 1)
	f.others = map[string]bool{"200:9": true}
	f.steps = nil
	require.Empty(t, f.radio().Owed("wlan0"), "it is in use, not owed")

	require.ErrorIs(t, f.radio().RestoreAbandoned(t.Context()), ErrInUse)
	_, err = f.radio().Enable(t.Context(), "wlan0")
	require.ErrorIs(t, err, ErrInUse)
	require.Empty(t, f.steps)

	require.NoError(t, f.radio().Restore(t.Context()), "asked for by hand")
	f.requireGivenBack(t)

	f.others = nil
	_, err = f.radio().Enable(t.Context(), "wlan0")
	require.NoError(t, err)
	require.NoError(t, f.radio().RestoreAbandoned(t.Context()), "a killed one's is taken back")
	f.requireGivenBack(t)
}

func TestEnableRefusesACardTheHostNeeds(t *testing.T) {
	card, cable := iface{name: "wlan0", real: true, up: true}, iface{name: "eth0", real: true, up: true}
	unplugged := cable
	unplugged.up = false
	for name, tt := range map[string]struct {
		routes []defaultRoute
		change func(*fakeHost)
		want   error
	}{
		"IPv4 only over the card": {routes: []defaultRoute{{iface: card}}, want: ErrOnlyWayOut},
		"IPv6 only over the card": {routes: []defaultRoute{{iface: card, ipv6: true}}, want: ErrOnlyWayOut},
		"the cable is unplugged":  {routes: []defaultRoute{{iface: card}, {iface: unplugged}}, want: ErrOnlyWayOut},
		"a cable beside it":       {routes: []defaultRoute{{iface: card}, {iface: cable, metric: 100}}},
		"no way out at all":       {},
		"a cable for IPv4 only": {
			routes: []defaultRoute{{iface: card}, {iface: cable}, {iface: card, ipv6: true}}, want: ErrOnlyWayOut,
		},
		"a cable for IPv6 only": {
			routes: []defaultRoute{{iface: card}, {iface: cable, ipv6: true}, {iface: card, ipv6: true}}, want: ErrOnlyWayOut,
		},
		"on a network":      {change: func(f *fakeHost) { f.joined = true }, want: wificapture.ErrConnected},
		"joining a network": {change: func(f *fakeHost) { f.joining = true }, want: wificapture.ErrConnected},
		"the only way out, joined": {
			routes: []defaultRoute{{iface: card}}, change: func(f *fakeHost) { f.joined = true }, want: ErrOnlyWayOut,
		},
		"nothing manages the card": {change: func(f *fakeHost) { f.noKeeper = true }, want: ErrUnmanaged},
		"the card is in a bond":    {change: func(f *fakeHost) { f.grouped = true }, want: ErrInGroup},
		"the link is down":         {change: func(f *fakeHost) { f.up["wlan0"] = false }, want: ErrDown},
		"the radio is off": {
			change: func(f *fakeHost) { f.up["wlan0"], f.off = false, errStep }, want: ErrSwitchedOff,
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFakeHost()
			f.routes = tt.routes
			if tt.change != nil {
				tt.change(f)
			}
			_, err := f.radio().Enable(t.Context(), "wlan0")
			require.ErrorIs(t, err, tt.want)
			if tt.want != nil {
				require.Empty(t, f.steps)
			}
		})
	}
}

func TestSomeoneElsesMonitorInterfaceStays(t *testing.T) {
	for _, alias := range []string{
		"lab capture", "seed-wifi-capture-x managed=wlan0 index=2", aliasMark,
		aliasMark + " managed=wlan0 index=2147483648 wiphy=0 owner=1", // above every interface number
		"", // also what a Seed killed before it marked its own leaves
	} {
		f := newFakeHost()
		f.ifaces = append(f.ifaces, nl80211.Interface{Index: 9, Name: MonitorName, Type: nl80211.IfTypeMonitor})
		f.alias[MonitorName] = alias

		require.NoError(t, f.radio().Restore(t.Context()))
		_, err := f.radio().Enable(t.Context(), "wlan0")
		require.ErrorIs(t, err, ErrNotOurs)
		require.Empty(t, f.steps, "alias %q", alias)
	}
}

func TestRestoreLeavesAlone(t *testing.T) {
	t.Run("a P2P device made since", func(t *testing.T) {
		f := newFakeHost()
		lent, err := f.radio().Enable(t.Context(), "wlan0")
		require.NoError(t, err)
		f.p2p[0].ID = 11
		f.steps = nil
		require.NoError(t, lent.GiveBack())
		require.False(t, slices.ContainsFunc(f.steps, func(s string) bool { return strings.HasPrefix(s, "resume") }))
	})
	t.Run("a host with no Wi-Fi", func(t *testing.T) {
		for _, none := range []error{nl80211.ErrUnsupported, nl80211.ErrNotAvailable} {
			r := Radio{open: func() (host, error) { return nil, none }, owed: &ledger{}}
			require.NoError(t, r.Restore(t.Context()))
		}
	})
}

func TestEnableRefusesAnotherKindOfInterface(t *testing.T) {
	f := newFakeHost()
	f.ifaces[0].Type = nl80211.IfTypeMonitor
	for _, name := range []string{"wlan0", "eth0"} {
		_, err := f.radio().Enable(t.Context(), name)
		require.ErrorContains(t, err, name)
	}
	require.Empty(t, f.steps)
}

// TestNextChannelGoesRound: every channel the card and the rules allow, in
// turn, and one refused since is passed over.
func TestNextChannelGoesRound(t *testing.T) {
	f := newFakeHost()
	lent, err := f.radio().Enable(t.Context(), "wlan0")
	require.NoError(t, err)
	f.steps = nil
	for range 4 {
		require.NoError(t, lent.NextChannel(t.Context()))
	}
	require.Equal(t, []string{
		"tune seedmon0 2412", "tune seedmon0 5180", "tune seedmon0 5260", "tune seedmon0 2412",
	}, f.steps)

	f.steps, f.failOn = nil, "tune seedmon0 5180"
	require.NoError(t, lent.NextChannel(t.Context()))
	require.Equal(t, []string{"tune seedmon0 5260"}, f.steps)
}

// NetworkManager may take the lost link for a failure and bring the card up in
// the middle of a capture, with a P2P device that is new.
func TestACardThatComesUpDuringACapture(t *testing.T) {
	for name, giveBack := range map[string]func(*fakeHost, wificapture.Monitor) error{
		"stopped": func(_ *fakeHost, lent wificapture.Monitor) error { return lent.GiveBack() },
		"killed":  func(f *fakeHost, _ wificapture.Monitor) error { return f.radio().Restore(t.Context()) },
	} {
		t.Run(name, func(t *testing.T) {
			f := newFakeHost()
			lent, err := f.radio().Enable(t.Context(), "wlan0")
			require.NoError(t, err)
			require.NoError(t, lent.NextChannel(t.Context()))
			f.p2p = append(f.p2p, nl80211.P2PDevice{ID: 9})
			f.up["wlan0"], f.running[9] = true, true

			require.ErrorIs(t, lent.NextChannel(t.Context()), wificapture.ErrCardUp)
			require.NoError(t, lent.TakeAgain(t.Context()))
			require.False(t, f.up["wlan0"] || f.running[9])
			require.NoError(t, lent.NextChannel(t.Context()))

			require.NoError(t, giveBack(f, lent))
			require.True(t, f.up["wlan0"] && f.running[9])
		})
	}
}

// Whatever cuts TakeAgain short, the P2P device that ran is started again.
func TestTakeAgainIsCutShort(t *testing.T) {
	cuts := map[string]func(*fakeHost){
		"the answer to the P2P stop is lost": func(f *fakeHost) { f.lost = "pause 9" },
	}
	for i, after := range []string{"wlan0 up=false", "the first mark", "pause 9"} {
		cuts["after "+after] = func(f *fakeHost) { f.killAt = len(f.steps) + i + 1 }
	}
	for name, cut := range cuts {
		for _, killed := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, killed %t", name, killed), func(t *testing.T) {
				f := newFakeHost()
				lent, err := f.radio().Enable(t.Context(), "wlan0")
				require.NoError(t, err)
				f.p2p = append(f.p2p, nl80211.P2PDevice{ID: 9})
				f.up["wlan0"], f.running[9] = true, true
				cut(f)
				require.Error(t, lent.TakeAgain(t.Context()))

				f.killAt = 0
				if killed {
					err = f.radio().Restore(t.Context())
				} else {
					err = lent.GiveBack()
				}
				require.NoError(t, err)
				require.True(t, f.up["wlan0"] && f.running[9])
				require.False(t, f.running[7])
				require.Len(t, f.ifaces, 2)
			})
		}
	}
}

func TestTakeAgainAfterTheGiveBack(t *testing.T) {
	f := newFakeHost()
	lent, err := f.radio().Enable(t.Context(), "wlan0")
	require.NoError(t, err)
	require.NoError(t, lent.GiveBack())
	require.ErrorIs(t, lent.TakeAgain(t.Context()), errGivenBack)
	f.requireGivenBack(t)
}

// One that did not run stays stopped, and the one from before is still owed.
func TestTakeAgainLeavesAStoppedP2PDevice(t *testing.T) {
	f := newFakeHost()
	lent, err := f.radio().Enable(t.Context(), "wlan0")
	require.NoError(t, err)
	f.p2p = append(f.p2p, nl80211.P2PDevice{ID: 9})
	f.up["wlan0"] = true
	require.NoError(t, lent.TakeAgain(t.Context()))
	require.NoError(t, f.radio().Restore(t.Context()))
	require.True(t, f.up["wlan0"] && f.running[7])
	require.False(t, f.running[9])
}

func TestWhetherTheMonitorInterfaceWasRemoved(t *testing.T) {
	for name, tt := range map[string]struct {
		change func(*fakeHost)
		want   bool
	}{
		"it is there": {func(*fakeHost) {}, false},
		"restore-wifi": {func(f *fakeHost) {
			other := f.radio() // a process of its own
			if err := other.Restore(context.Background()); err != nil {
				panic(err)
			}
		}, true},
		"off, and gone a moment later": {func(f *fakeHost) {
			f.up[MonitorName] = false
			f.onLink = func() { f.ifaces = f.ifaces[:2] }
		}, true},
		"off for good":                   {func(f *fakeHost) { f.up[MonitorName] = false }, false},
		"the card is gone too":           {func(f *fakeHost) { f.ifaces = f.ifaces[1:2] }, false},
		"nobody answers":                 {func(f *fakeHost) { f.dead = true }, false},
		"the radio is blocked":           {func(f *fakeHost) { f.up[MonitorName], f.off = false, errStep }, false},
		"another one has taken its name": {func(f *fakeHost) { f.ifaces[2].Index = 12 }, true},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f := newFakeHost()
				lent, err := f.radio().Enable(t.Context(), "wlan0")
				require.NoError(t, err)
				tt.change(f)
				require.Equal(t, tt.want, lent.Removed(t.Context()))
			})
		})
	}
}

// Busy for another reason is an error like any other: the card stays as it is.
func TestABusyRadioWhoseCardIsDown(t *testing.T) {
	f := newFakeHost()
	lent, err := f.radio().Enable(t.Context(), "wlan0")
	require.NoError(t, err)
	f.running[7] = true
	err = lent.NextChannel(t.Context())
	require.ErrorIs(t, err, syscall.EBUSY)
	require.NotErrorIs(t, err, wificapture.ErrCardUp)
	require.True(t, f.running[7])
}

func TestNextChannelFailsWhenEveryChannelIsRefused(t *testing.T) {
	f := newFakeHost()
	f.freqs[0] = []uint32{2412}
	lent, err := f.radio().Enable(t.Context(), "wlan0")
	require.NoError(t, err)
	f.failOn = "tune seedmon0 2412"
	require.ErrorIs(t, lent.NextChannel(t.Context()), errStep)
	require.NoError(t, lent.GiveBack())
	f.requireGivenBack(t)
}

// TestGiveBackAfterAHopWasCutShort: the stop that ends a capture often lands in
// the middle of a channel change.
func TestGiveBackAfterAHopWasCutShort(t *testing.T) {
	f := newFakeHost()
	ctx, cancel := context.WithCancel(t.Context())
	lent, err := f.radio().Enable(ctx, "wlan0")
	require.NoError(t, err)
	f.cancelOn, f.cancel = "tune seedmon0 2412", cancel
	require.ErrorIs(t, lent.NextChannel(ctx), context.Canceled)
	require.NoError(t, lent.GiveBack())
	f.requireGivenBack(t)
}

// An answer that never comes ends the capture, not only the hop.
func TestAHopWithoutAnAnswer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFakeHost()
		lent, err := f.radio().Enable(t.Context(), "wlan0")
		require.NoError(t, err)
		f.hangOn = "tune seedmon0 2412"
		begun := time.Now()
		require.ErrorIs(t, lent.NextChannel(t.Context()), context.DeadlineExceeded)
		require.Equal(t, stepLimit, time.Since(begun))
		require.NoError(t, lent.GiveBack())
		f.requireGivenBack(t)
	})
}

// The connection can report the deadline before the context does. The answer is
// then still unread, so nothing more may be asked on it.
func TestAHopWhoseConnectionTimesOutFirst(t *testing.T) {
	f := newFakeHost()
	lent, err := f.radio().Enable(t.Context(), "wlan0")
	require.NoError(t, err)
	f.steps, f.late = nil, "tune seedmon0 2412"
	require.ErrorIs(t, lent.NextChannel(t.Context()), os.ErrDeadlineExceeded)
	require.Empty(t, f.steps)
}

func TestEnableRefusesARadioWithNoChannel(t *testing.T) {
	f := newFakeHost()
	f.freqs[0] = nil
	_, err := f.radio().Enable(t.Context(), "wlan0")
	require.ErrorContains(t, err, "no channel")
	require.Empty(t, f.steps)
}
