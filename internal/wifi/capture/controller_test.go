package wificapture_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/gopacket/gopacket"
	"github.com/gopacket/gopacket/layers"

	"github.com/MustardSeedNetworks/seed/internal/capture"
	wificapture "github.com/MustardSeedNetworks/seed/internal/wifi/capture"
)

// desk is a host with one card: what the controller asks of it, and what it did.
type desk struct {
	*fakeEnabler

	mu      sync.Mutex
	wanted  wificapture.Wanted
	uplink  wificapture.Uplink
	problem wificapture.Problem
	// owed is the command that gives the card back; putBackErr is what a second
	// try to do so answers.
	owed       string
	putBackErr error
	loadErr    error
	saveErr    error
	hangs      bool // taking the card takes until its caller gives up
	saveHangs  int  // how many times saving takes until its caller gives up
	lostIPv4   bool // of the ways out UplinkElsewhere stands for
	// checking, if set, holds up the question whether a capture is allowed.
	checking chan struct{}
	ended    []wificapture.Problem
	// dies is how long a capture lasts before its handle fails; 0 is for ever.
	dies time.Duration
	// back is when the card was given back, if it was.
	back time.Time
}

// rest is 30 s from back on.
func (d *desk) rest(string) time.Duration {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.back.IsZero() {
		return 0
	}
	return max(0, 30*time.Second-time.Since(d.back))
}

func (d *desk) Load(context.Context) (wificapture.Wanted, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.wanted, d.loadErr
}

func (d *desk) Save(ctx context.Context, w wificapture.Wanted) error {
	d.mu.Lock()
	if d.saveHangs > 0 {
		d.saveHangs--
		d.mu.Unlock()
		<-ctx.Done()
		return ctx.Err()
	}
	defer d.mu.Unlock()
	if d.saveErr != nil {
		return d.saveErr
	}
	d.wanted = w
	return nil
}

func (d *desk) Enable(ctx context.Context, card string) (wificapture.Monitor, error) {
	if d.hangs {
		<-ctx.Done()
		time.Sleep(3 * time.Second) // giving the card back
		return nil, ctx.Err()
	}
	return d.fakeEnabler.Enable(ctx, card)
}

func (d *desk) allowed(string) wificapture.Problem {
	d.mu.Lock()
	checking := d.checking
	d.mu.Unlock()
	if checking != nil {
		<-checking
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.problem
}

func (d *desk) waysOut(string) (wificapture.WaysOut, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	there := d.uplink == wificapture.UplinkElsewhere
	return wificapture.WaysOut{IPv4: there && !d.lostIPv4, IPv6: there}, nil
}

func (d *desk) change(do func()) { d.mu.Lock(); defer d.mu.Unlock(); do() }

func (d *desk) stored() wificapture.Wanted {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.wanted
}

func (d *desk) setUplink(up wificapture.Uplink) { d.change(func() { d.uplink = up }) }

func (d *desk) OpenLive(string, int32, bool, time.Duration) (capture.Handle, error) {
	h := &deskHandle{closed: make(chan struct{})}
	if d.dies > 0 {
		h.dies = time.After(d.dies)
	}
	return h, nil
}

type deskHandle struct {
	once   sync.Once
	closed chan struct{}
	dies   <-chan time.Time
}

func (h *deskHandle) ReadPacketData() ([]byte, gopacket.CaptureInfo, error) {
	select {
	case <-h.closed:
	case <-h.dies:
	case <-time.After(100 * time.Millisecond):
		return nil, gopacket.CaptureInfo{}, capture.ErrTimeout
	}
	return nil, gopacket.CaptureInfo{}, io.EOF
}

func (*deskHandle) SetBPFFilter(string) error    { return nil }
func (*deskHandle) LinkType() layers.LinkType    { return layers.LinkTypeIEEE80211Radio }
func (*deskHandle) WritePacketData([]byte) error { return nil }
func (h *deskHandle) Close()                     { h.once.Do(func() { close(h.closed) }) }

// serve runs a controller on d until the test, or the returned kill, ends it.
func serve(t *testing.T, d *desk) (*wificapture.Controller, func()) {
	t.Helper()
	if d.fakeEnabler == nil {
		d.fakeEnabler = &fakeEnabler{}
	}
	c := wificapture.NewController(
		wificapture.New(d, &fakeSink{}, d, wificapture.WithLogger(slog.New(slog.DiscardHandler))),
		wificapture.Host{
			Store:     d,
			Allowed:   d.allowed,
			WaysOut:   d.waysOut,
			Uplink:    func(string) (wificapture.Uplink, error) { d.mu.Lock(); defer d.mu.Unlock(); return d.uplink, nil },
			Owed:      func(string) string { d.mu.Lock(); defer d.mu.Unlock(); return d.owed },
			GivenBack: func(string) { d.change(func() { d.back = time.Now() }) },
			Rest:      d.rest,
			PutBack:   func(context.Context, string) error { return d.putBackErr },
			Ended: func(_ context.Context, _ string, why wificapture.Problem) {
				d.change(func() { d.ended = append(d.ended, why) })
			},
		})
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- c.Run(ctx) }()
	kill := sync.OnceFunc(func() {
		cancel()
		if err := <-done; err != nil {
			t.Errorf("Run = %v", err)
		}
	})
	t.Cleanup(kill)
	synctest.Wait()
	return c, kill
}

func wantStatus(t *testing.T, c *wificapture.Controller, want wificapture.Status) {
	t.Helper()
	synctest.Wait()
	if got := c.Status(); got != want {
		t.Errorf("status %+v, want %+v", got, want)
	}
}

func TestStartAndStop(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := &desk{}
		c, _ := serve(t, d)
		wantStatus(t, c, wificapture.Status{State: wificapture.StateOff})

		// The operator's own Start does not look at the host's routes.
		if err := c.Start(t.Context(), "wlan1"); err != nil {
			t.Fatal(err)
		}
		if got := c.Status(); got.State != wificapture.StateOn {
			t.Errorf("Start answered while the status was still %+v", got)
		}
		wantStatus(t, c, wificapture.Status{State: wificapture.StateOn, Card: "wlan1"})
		if err := c.Start(t.Context(), "wlan1"); err != nil {
			t.Errorf("a second Start = %v", err)
		}
		if err := c.Start(t.Context(), "wlan2"); !errors.Is(err, wificapture.ErrAlreadyOn) {
			t.Errorf("Start on another card = %v", err)
		}

		if err := c.Stop(t.Context()); err != nil {
			t.Fatal(err)
		}
		// Stop answers with the card already back.
		if taken, back := d.counts(); taken != 1 || back != 1 {
			t.Errorf("taken %d times, given back %d", taken, back)
		}
		if got := d.stored(); got.Card != "" {
			t.Errorf("still wanted after Stop: %+v", got)
		}
		wantStatus(t, c, wificapture.Status{State: wificapture.StateOff})
	})
}

// A start that fails with the operator there is theirs to repeat.
func TestAFailedStartIsNotRepeated(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := &desk{fakeEnabler: &fakeEnabler{err: io.ErrClosedPipe}, uplink: wificapture.UplinkElsewhere}
		c, _ := serve(t, d)
		if err := c.Start(t.Context(), "wlan1"); !errors.Is(err, io.ErrClosedPipe) {
			t.Errorf("Start = %v, want the reason", err)
		}
		time.Sleep(time.Hour)
		if taken, _ := d.counts(); taken != 1 || d.stored().Card != "" {
			t.Errorf("tried %d times, wanted %+v", taken, d.stored())
		}
		wantStatus(t, c, wificapture.Status{State: wificapture.StateOff})
	})
}

func failedAt(ago ...time.Duration) wificapture.Wanted {
	var w wificapture.Wanted
	for _, d := range ago {
		w.Failures = append(w.Failures, time.Date(2026, time.January, 2, 3, 4, 0, 0, time.UTC).Add(d))
	}
	return w
}

func TestAfterARestart(t *testing.T) {
	const card = "wlan1"
	for _, tt := range []struct {
		name string
		desk *desk
		want wificapture.Status
		// forgotten is a capture that would not come back after another restart.
		forgotten bool
	}{
		{
			"the cable carries the host", &desk{uplink: wificapture.UplinkElsewhere},
			wificapture.Status{State: wificapture.StateOn, Card: card},
			false,
		},
		{
			"the card carries the host", &desk{uplink: wificapture.UplinkCard},
			wificapture.Status{State: wificapture.StateOff, Card: card, Problem: wificapture.ProblemUplink},
			false,
		},
		{
			"no route at all", &desk{},
			wificapture.Status{State: wificapture.StateOff, Card: card, Problem: wificapture.ProblemNoRoute},
			false,
		},
		{
			"approval withdrawn", &desk{uplink: wificapture.UplinkElsewhere, problem: wificapture.ProblemNotApproved},
			wificapture.Status{State: wificapture.StateOff, Card: card, Problem: wificapture.ProblemNotApproved},
			true,
		},
		{
			// Long ago, and still a reason to leave the card alone.
			"three failures in a short while",
			&desk{uplink: wificapture.UplinkElsewhere, wanted: failedAt(0, time.Minute, 2*time.Minute)},
			wificapture.Status{State: wificapture.StateOff, Card: card, Problem: wificapture.ProblemGaveUp},
			false,
		},
		{
			"three failures, far apart",
			&desk{uplink: wificapture.UplinkElsewhere, wanted: failedAt(0, 6*time.Minute, 12*time.Minute)},
			wificapture.Status{State: wificapture.StateOn, Card: card},
			false,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				tt.desk.wanted.Card = card
				c, _ := serve(t, tt.desk)
				time.Sleep(3 * time.Minute)
				wantStatus(t, c, tt.want)
				if forgotten := tt.desk.stored().Card == ""; forgotten != tt.forgotten {
					t.Errorf("forgotten: %v", forgotten)
				}
				var ended []wificapture.Problem
				if tt.want.Problem != wificapture.ProblemNone {
					ended = append(ended, tt.want.Problem)
				}
				if !slices.Equal(tt.desk.ended, ended) {
					t.Errorf("recorded %v, want %v", tt.desk.ended, ended)
				}
			})
		})
	}
}

// After a boot the cable's address comes later than Seed does.
func TestARestartWaitsForTheCable(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := &desk{wanted: wificapture.Wanted{Card: "wlan1"}, uplink: wificapture.UplinkCard}
		c, _ := serve(t, d)
		time.Sleep(time.Minute)
		wantStatus(t, c, wificapture.Status{State: wificapture.StateWaiting, Card: "wlan1"})
		if taken, _ := d.counts(); taken != 0 {
			t.Fatal("the card was taken while it carried the host")
		}
		d.setUplink(wificapture.UplinkElsewhere)
		time.Sleep(5 * time.Second)
		wantStatus(t, c, wificapture.Status{State: wificapture.StateOn, Card: "wlan1"})
	})
}

// The card has just gone back when Seed starts, so the capture waits, and that is
// neither a failure nor its end.
func TestARestartWaitsAfterTheGiveBack(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := &desk{wanted: wificapture.Wanted{Card: "wlan1"}, uplink: wificapture.UplinkElsewhere}
		c, _ := serve(t, d)
		time.Sleep(29 * time.Second)
		wantStatus(t, c, wificapture.Status{State: wificapture.StateWaiting, Card: "wlan1"})
		if taken, _ := d.counts(); taken != 0 || len(d.stored().Failures) != 0 {
			t.Errorf("taken %d times, stored %+v", taken, d.stored())
		}
		time.Sleep(2 * time.Second)
		wantStatus(t, c, wificapture.Status{State: wificapture.StateOn, Card: "wlan1"})
		if len(d.ended) != 0 {
			t.Errorf("recorded %v", d.ended)
		}
	})
}

// Taking the card may itself find one to give back first.
func TestACardReleasedAtTheLastMomentIsNoFailure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		en := &fakeEnabler{err: wificapture.ErrReleased}
		d := &desk{fakeEnabler: en, wanted: wificapture.Wanted{Card: "wlan1"}, uplink: wificapture.UplinkElsewhere}
		c, _ := serve(t, d)
		time.Sleep(61 * time.Second) // between two tries
		if taken, _ := en.counts(); taken < 4 || len(d.stored().Failures) != 0 || len(d.ended) != 0 {
			t.Errorf("tried %d times, stored %+v, recorded %v", taken, d.stored(), d.ended)
		}
		en.mu.Lock()
		en.err = nil
		en.mu.Unlock()
		time.Sleep(3 * time.Second)
		wantStatus(t, c, wificapture.Status{State: wificapture.StateOn, Card: "wlan1"})
	})
}

func TestStartAndStopEndTheWait(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := &desk{wanted: wificapture.Wanted{Card: "wlan1"}}
		c, kill := serve(t, d)
		if err := c.Start(t.Context(), "wlan2"); err != nil {
			t.Fatal(err)
		}
		wantStatus(t, c, wificapture.Status{State: wificapture.StateOn, Card: "wlan2"})
		kill()

		c, _ = serve(t, d)
		wantStatus(t, c, wificapture.Status{State: wificapture.StateWaiting, Card: "wlan2"})
		if err := c.Stop(t.Context()); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Hour)
		wantStatus(t, c, wificapture.Status{State: wificapture.StateOff})
		if got := d.stored(); got.Card != "" {
			t.Errorf("still wanted after Stop: %+v", got)
		}
	})
}

// Whoever keeps switching the card on gets it. Seed tries three times, however far
// apart and also across a restart, and then waits for a start by hand.
func TestCapturesThatSomethingElseCutsShort(t *testing.T) {
	for why, want := range map[error]wificapture.Problem{
		wificapture.ErrCardUp:    wificapture.ProblemSwitchedOn,
		wificapture.ErrRadioBusy: wificapture.ProblemRadioBusy,
	} {
		for _, apart := range []time.Duration{time.Minute, 20 * time.Minute} {
			t.Run(fmt.Sprintf("%s, %s apart", want, apart), func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) { cutShortThreeTimes(t, why, want, apart) })
			})
		}
	}
}

// A probe that is interrupted once in a while goes on capturing: one interruption
// after a long run is the first of a new count.
func TestALongRunBeginsANewCount(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		on := wificapture.Status{State: wificapture.StateOn, Card: "wlan1"}
		en := &fakeEnabler{}
		c, _ := serve(t, &desk{fakeEnabler: en, uplink: wificapture.UplinkElsewhere})
		if err := c.Start(t.Context(), "wlan1"); err != nil {
			t.Fatal(err)
		}
		cutShort := func() { en.interrupt(wificapture.ErrCardUp); time.Sleep(time.Minute) }
		cutShort()
		cutShort()
		time.Sleep(25 * time.Hour)
		cutShort()
		wantStatus(t, c, on)
		cutShort()
		wantStatus(t, c, on)
		cutShort()
		wantStatus(t, c, wificapture.Status{
			State: wificapture.StateOff, Card: "wlan1", Problem: wificapture.ProblemSwitchedOn,
		})
	})
}

func cutShortThreeTimes(t *testing.T, why error, want wificapture.Problem, apart time.Duration) {
	t.Helper()
	on := wificapture.Status{State: wificapture.StateOn, Card: "wlan1"}
	off := wificapture.Status{State: wificapture.StateOff, Card: "wlan1", Problem: want}
	en := &fakeEnabler{}
	d := &desk{fakeEnabler: en, uplink: wificapture.UplinkElsewhere}
	cutShort := func() { en.interrupt(why); time.Sleep(apart) }

	c, kill := serve(t, d)
	if err := c.Start(t.Context(), "wlan1"); err != nil {
		t.Fatal(err)
	}
	cutShort()
	wantStatus(t, c, on)
	kill()
	c, kill = serve(t, d)
	time.Sleep(time.Minute)
	cutShort()
	wantStatus(t, c, on)
	cutShort()
	wantStatus(t, c, off)
	if taken, back := en.counts(); taken != 4 || back != 4 {
		t.Errorf("taken %d times, given back %d, want 4 and 4", taken, back)
	}
	if !slices.Equal(d.ended, []wificapture.Problem{want}) || d.stored().Card != "" {
		t.Errorf("recorded %v, still wanted: %+v", d.ended, d.stored())
	}
	kill()
	c, _ = serve(t, d)
	time.Sleep(time.Hour)
	wantStatus(t, c, off)

	if err := c.Start(t.Context(), "wlan1"); err != nil {
		t.Fatal(err)
	}
	cutShort()
	cutShort()
	wantStatus(t, c, on)
}

// Whoever takes the radio back keeps it, and the page says why the capture is
// off, also after a restart of Seed.
func TestACaptureThatSeedEndedStaysOff(t *testing.T) {
	for _, tt := range []struct {
		why wificapture.Problem
		end func(*desk)
	}{
		{wificapture.ProblemRemoved, func(d *desk) { d.remove() }},
		{wificapture.ProblemNotApproved, func(d *desk) {
			d.change(func() { d.problem = wificapture.ProblemNotApproved })
		}},
	} {
		t.Run(string(tt.why), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				d := &desk{fakeEnabler: &fakeEnabler{}, uplink: wificapture.UplinkElsewhere}
				c, kill := serve(t, d)
				if err := c.Start(t.Context(), "wlan1"); err != nil {
					t.Fatal(err)
				}
				tt.end(d)
				ended := wificapture.Status{State: wificapture.StateOff, Card: "wlan1", Problem: tt.why}
				time.Sleep(time.Hour)
				wantStatus(t, c, ended)
				kill()

				c, _ = serve(t, d)
				time.Sleep(time.Hour)
				wantStatus(t, c, ended)
				if taken, back := d.counts(); taken != 1 || back != 1 {
					t.Errorf("taken %d times, given back %d, want 1 and 1", taken, back)
				}
				if !slices.Equal(d.ended, []wificapture.Problem{tt.why}) {
					t.Errorf("recorded %v, want it once", d.ended)
				}
			})
		})
	}
}

// A card that is on a network at a restart is left there, and asked about once.
func TestARestartWithTheCardConnected(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		en := &fakeEnabler{err: wificapture.ErrConnected}
		d := &desk{fakeEnabler: en, uplink: wificapture.UplinkElsewhere, wanted: wificapture.Wanted{Card: "wlan1"}}
		c, _ := serve(t, d)
		time.Sleep(time.Hour)
		wantStatus(t, c, wificapture.Status{
			State: wificapture.StateOff, Card: "wlan1", Problem: wificapture.ProblemConnected,
		})
		if taken, _ := en.counts(); taken != 1 || d.stored().Card != "" {
			t.Errorf("tried %d times, still wanted: %+v", taken, d.stored())
		}
	})
}

func TestAStartReplacesWhyTheLastCaptureEnded(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := &desk{wanted: wificapture.Wanted{
			Ended: wificapture.Ended{Card: "wlan1", Problem: wificapture.ProblemRemoved},
		}}
		c, kill := serve(t, d)
		wantStatus(t, c, wificapture.Status{
			State: wificapture.StateOff, Card: "wlan1", Problem: wificapture.ProblemRemoved,
		})
		if err := c.Start(t.Context(), "wlan1"); err != nil {
			t.Fatal(err)
		}
		if err := c.Stop(t.Context()); err != nil {
			t.Fatal(err)
		}
		kill()
		c, _ = serve(t, d)
		wantStatus(t, c, wificapture.Status{State: wificapture.StateOff})
	})
}

// The reason survives a card that the operator has to give back by hand.
func TestWhyACaptureEndedOutlivesTheGiveBack(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		en := &fakeEnabler{restoreErr: wificapture.ErrNotGivenBack}
		d := &desk{fakeEnabler: en, uplink: wificapture.UplinkElsewhere, owed: "sudo give it back"}
		c, _ := serve(t, d)
		if err := c.Start(t.Context(), "wlan1"); err != nil {
			t.Fatal(err)
		}
		en.remove()
		time.Sleep(time.Minute)
		wantStatus(t, c, wificapture.Status{
			State: wificapture.StateOff, Card: "wlan1",
			Problem: wificapture.ProblemNotGivenBack, Command: "sudo give it back",
		})
		d.change(func() { d.owed = "" })
		time.Sleep(time.Minute)
		wantStatus(t, c, wificapture.Status{
			State: wificapture.StateOff, Card: "wlan1", Problem: wificapture.ProblemRemoved,
		})
	})
}

func TestThreeFailuresInAShortWhileEndIt(t *testing.T) {
	for _, tt := range []struct {
		name  string
		dies  time.Duration
		taken int
		want  wificapture.Status
	}{
		{"each at once", time.Second, 3, wificapture.Status{
			State: wificapture.StateOff, Card: "wlan1", Problem: wificapture.ProblemGaveUp,
		}},
		{"each after four minutes", 4 * time.Minute, 3, wificapture.Status{
			State: wificapture.StateOff, Card: "wlan1", Problem: wificapture.ProblemGaveUp,
		}},
		{
			"each after a long while", 9*time.Minute + 55*time.Second, 6,
			wificapture.Status{State: wificapture.StateOn, Card: "wlan1"},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				d := &desk{uplink: wificapture.UplinkElsewhere, dies: tt.dies}
				c, _ := serve(t, d)
				if err := c.Start(t.Context(), "wlan1"); err != nil {
					t.Fatal(err)
				}
				time.Sleep(55 * time.Minute)
				wantStatus(t, c, tt.want)
				if taken, _ := d.counts(); taken != tt.taken {
					t.Errorf("taken %d times, want %d", taken, tt.taken)
				}
			})
		})
	}
}

// A start is counted before it is tried, and a clean end takes the count back,
// so restarting Seed often is not a failure and a crash in a start is one.
func TestWhatCountsAsAFailure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := &desk{uplink: wificapture.UplinkElsewhere}
		c, kill := serve(t, d)
		if err := c.Start(t.Context(), "wlan1"); err != nil {
			t.Fatal(err)
		}
		if got := d.stored(); got.Card != "wlan1" || len(got.Failures) != 1 {
			t.Errorf("right after the start: %+v", got)
		}
		kill()
		for range 5 {
			c, kill = serve(t, d)
			time.Sleep(31 * time.Second)
			wantStatus(t, c, wificapture.Status{State: wificapture.StateOn, Card: "wlan1"})
			kill()
		}
		_, _ = serve(t, d)
		time.Sleep(11 * time.Minute)
		if got := d.stored(); len(got.Failures) != 0 {
			t.Errorf("after it has lasted: %+v", got)
		}
	})
}

// What allowed a capture can end while it runs.
func TestARunningCaptureEnds(t *testing.T) {
	for _, tt := range []struct {
		name   string
		uplink wificapture.Uplink // at the start
		change func(*desk)
		want   wificapture.Problem
	}{
		{
			"approval withdrawn", wificapture.UplinkElsewhere,
			func(d *desk) { d.problem = wificapture.ProblemNotApproved }, wificapture.ProblemNotApproved,
		},
		{
			"license ended", wificapture.UplinkNone,
			func(d *desk) { d.problem = wificapture.ProblemUnlicensed }, wificapture.ProblemUnlicensed,
		},
		{
			"cable pulled", wificapture.UplinkElsewhere,
			func(d *desk) { d.uplink = wificapture.UplinkNone }, wificapture.ProblemUplink,
		},
		{
			"only the way over IPv4 lost", wificapture.UplinkElsewhere,
			func(d *desk) { d.lostIPv4 = true }, wificapture.ProblemUplink,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				d := &desk{uplink: tt.uplink}
				c, _ := serve(t, d)
				if err := c.Start(t.Context(), "wlan1"); err != nil {
					t.Fatal(err)
				}
				time.Sleep(time.Hour)
				wantStatus(t, c, wificapture.Status{State: wificapture.StateOn, Card: "wlan1"})
				d.change(func() { tt.change(d) })
				time.Sleep(12 * time.Second)
				wantStatus(t, c, wificapture.Status{State: wificapture.StateOff, Card: "wlan1", Problem: tt.want})
				if taken, back := d.counts(); taken != 1 || back != 1 {
					t.Errorf("taken %d times, given back %d", taken, back)
				}
				if got := d.stored(); got.Card != "" {
					t.Errorf("Seed would start it again unasked: %+v", got)
				}
				if !slices.Equal(d.ended, []wificapture.Problem{tt.want}) {
					t.Errorf("recorded %v", d.ended)
				}
			})
		})
	}
}

// What a capture asks of the rest of Seed can hang. Stop gives the card back
// all the same.
func TestStopDoesNotWaitForAQuestion(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := &desk{uplink: wificapture.UplinkElsewhere, checking: make(chan struct{})}
		defer close(d.checking)
		c, _ := serve(t, d)
		if err := c.Start(t.Context(), "wlan1"); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Minute)
		hops := d.hopCount()
		time.Sleep(time.Second)
		if d.hopCount() == hops {
			t.Error("the capture stands still")
		}
		begun := time.Now()
		if err := c.Stop(t.Context()); err != nil {
			t.Error(err)
		}
		if took := time.Since(begun); took > time.Second {
			t.Errorf("Stop took %v", took)
		}
		if _, back := d.counts(); back != 1 {
			t.Error("the card was not given back")
		}
	})
}

func TestStopWithAStoreThatHangs(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := &desk{uplink: wificapture.UplinkElsewhere}
		c, _ := serve(t, d)
		if err := c.Start(t.Context(), "wlan1"); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Minute)
		d.change(func() { d.saveHangs = 1 })
		begun, stopped := time.Now(), make(chan error, 1)
		go func() { stopped <- c.Stop(t.Context()) }()
		time.Sleep(time.Second)
		if _, back := d.counts(); back != 1 {
			t.Error("the card was not given back at once")
		}
		if err := <-stopped; err != nil {
			t.Errorf("Stop = %v", err)
		}
		if took := time.Since(begun); took != 10*time.Second {
			t.Errorf("Stop took %v", took)
		}
		if got := d.stored(); got.Card != "" {
			t.Errorf("still wanted: %+v", got)
		}
	})
}

// One look that finds no way out is not a pulled cable.
func TestALostRouteIsLookedAtTwice(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := &desk{uplink: wificapture.UplinkElsewhere}
		c, _ := serve(t, d)
		if err := c.Start(t.Context(), "wlan1"); err != nil {
			t.Fatal(err)
		}
		for range 10 {
			time.Sleep(6 * time.Second)
			d.setUplink(wificapture.UplinkNone)
			time.Sleep(4 * time.Second)
			d.setUplink(wificapture.UplinkElsewhere)
		}
		wantStatus(t, c, wificapture.Status{State: wificapture.StateOn, Card: "wlan1"})
	})
}

// A host that had no other way out at the start has none to lose.
func TestACaptureOnAHostWithoutARouteGoesOn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, _ := serve(t, &desk{})
		if err := c.Start(t.Context(), "wlan1"); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Hour)
		wantStatus(t, c, wificapture.Status{State: wificapture.StateOn, Card: "wlan1"})
	})
}

// A start that hangs answers once the card is back, and nothing comes on later.
func TestAStartThatHangs(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := &desk{hangs: true, uplink: wificapture.UplinkElsewhere}
		c, _ := serve(t, d)
		begun := time.Now()
		if err := c.Start(t.Context(), "wlan1"); !errors.Is(err, wificapture.ErrTooSlow) {
			t.Errorf("Start = %v", err)
		}
		if took := time.Since(begun); took != 33*time.Second {
			t.Errorf("answered after %v, want the wait and the give-back", took)
		}
		time.Sleep(time.Hour)
		wantStatus(t, c, wificapture.Status{State: wificapture.StateOff})
		if got := d.stored(); got.Card != "" {
			t.Errorf("still wanted: %+v", got)
		}
	})
}

// The client can go while a start that took too long is undone. That start does
// not come back after a restart either.
func TestAStartThatHangsAndIsLeftAlone(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := &desk{hangs: true, uplink: wificapture.UplinkElsewhere}
		c, _ := serve(t, d)
		ctx, cancel := context.WithTimeout(t.Context(), 31*time.Second)
		defer cancel()
		if err := c.Start(ctx, "wlan1"); !errors.Is(err, wificapture.ErrTooSlow) {
			t.Errorf("Start = %v", err)
		}
		if got := d.stored(); got.Card != "" {
			t.Errorf("still wanted: %+v", got)
		}
		wantStatus(t, c, wificapture.Status{State: wificapture.StateOff})
	})
}

// A Stop that cannot be saved says so, and is saved as soon as that works.
func TestAStopThatIsNotSaved(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := &desk{}
		c, _ := serve(t, d)
		if err := c.Start(t.Context(), "wlan1"); err != nil {
			t.Fatal(err)
		}
		d.change(func() { d.saveErr = io.ErrShortWrite })
		if err := c.Stop(t.Context()); !errors.Is(err, wificapture.ErrNotSaved) {
			t.Errorf("Stop = %v", err)
		}
		wantStatus(t, c, wificapture.Status{State: wificapture.StateOff})
		if _, back := d.counts(); back != 1 {
			t.Error("the card was not given back")
		}
		d.change(func() { d.saveErr = nil })
		time.Sleep(6 * time.Second)
		if got := d.stored(); got.Card != "" {
			t.Errorf("still wanted: %+v", got)
		}
	})
}

// A database that cannot be read is not a capture that is off.
func TestTheStoreIsReadAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := &desk{
			wanted:  wificapture.Wanted{Card: "wlan1"},
			loadErr: io.ErrUnexpectedEOF,
			uplink:  wificapture.UplinkElsewhere,
		}
		c, _ := serve(t, d)
		time.Sleep(time.Minute)
		wantStatus(t, c, wificapture.Status{State: wificapture.StateOff})
		d.change(func() { d.loadErr = nil })
		time.Sleep(36 * time.Second)
		wantStatus(t, c, wificapture.Status{State: wificapture.StateOn, Card: "wlan1"})
	})
}

func TestACardThatDoesNotComeBack(t *testing.T) {
	const command = "sudo give it back"
	problem := wificapture.Status{
		State: wificapture.StateOff, Card: "wlan1", Problem: wificapture.ProblemNotGivenBack, Command: command,
	}
	lost := func(t *testing.T) (*desk, *wificapture.Controller) {
		t.Helper()
		d := &desk{
			fakeEnabler: &fakeEnabler{restoreErr: wificapture.ErrNotGivenBack},
			uplink:      wificapture.UplinkElsewhere, owed: command, putBackErr: io.ErrClosedPipe,
		}
		c, _ := serve(t, d)
		if err := c.Start(t.Context(), "wlan1"); err != nil {
			t.Fatal(err)
		}
		if err := c.Stop(t.Context()); !errors.Is(err, wificapture.ErrNotGivenBack) {
			t.Errorf("Stop = %v", err)
		}
		time.Sleep(time.Hour)
		wantStatus(t, c, problem)
		return d, c
	}
	t.Run("the operator runs the command", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			d, c := lost(t)
			d.change(func() { d.owed = "" })
			time.Sleep(6 * time.Second)
			wantStatus(t, c, wificapture.Status{State: wificapture.StateOff})
		})
	})
	t.Run("another Stop tries again", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			d, c := lost(t)
			d.putBackErr = nil
			if err := c.Stop(t.Context()); err != nil {
				t.Errorf("Stop = %v", err)
			}
			wantStatus(t, c, wificapture.Status{State: wificapture.StateOff})
		})
	})
	t.Run("a Start that is refused keeps the problem", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			d, c := lost(t)
			d.err = io.ErrNoProgress
			if err := c.Start(t.Context(), "wlan1"); !errors.Is(err, io.ErrNoProgress) {
				t.Errorf("Start = %v", err)
			}
			wantStatus(t, c, problem)
		})
	})
}

// A killed Seed left the card down with no record. The page names the command,
// and the capture comes back only once the card has.
func TestARestartWithTheCardStillDown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := &desk{wanted: wificapture.Wanted{Card: "wlan1"}, uplink: wificapture.UplinkElsewhere, owed: "sudo up"}
		c, _ := serve(t, d)
		time.Sleep(time.Minute)
		wantStatus(t, c, wificapture.Status{
			State: wificapture.StateOff, Card: "wlan1", Problem: wificapture.ProblemNotGivenBack, Command: "sudo up",
		})
		if taken, _ := d.counts(); taken != 0 {
			t.Error("the card was taken")
		}
		d.change(func() { d.owed = "" })
		time.Sleep(3 * time.Second)
		wantStatus(t, c, wificapture.Status{State: wificapture.StateOn, Card: "wlan1"})
	})
}
