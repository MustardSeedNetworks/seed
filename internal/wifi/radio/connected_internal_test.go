package radio

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"

	wificapture "github.com/MustardSeedNetworks/seed/internal/wifi/capture"
)

func TestConnected(t *testing.T) {
	for name, tt := range map[string]struct {
		change func(*fakeHost)
		want   bool
	}{
		"not connected":      {change: func(*fakeHost) {}},
		"on a network":       {change: func(f *fakeHost) { f.joined = true }, want: true},
		"joining one":        {change: func(f *fakeHost) { f.joining = true }, want: true},
		"nothing to be read": {change: func(f *fakeHost) { f.dead = true }},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFakeHost()
			tt.change(f)
			require.Equal(t, tt.want, f.radio().Connected(t.Context(), "wlan0"))
			require.False(t, f.radio().Connected(t.Context(), "wlan1"), "the other card")
			require.Empty(t, f.steps)
		})
	}
}

// takenBefore is a host whose card another Seed took and left behind.
func takenBefore(t *testing.T) *fakeHost {
	t.Helper()
	f := newFakeHost()
	_, err := f.radio().Enable(t.Context(), "wlan0")
	require.NoError(t, err)
	f.steps = nil
	return f
}

// A card that an earlier version took off its network goes back to it at once,
// whatever it does by then.
func TestATakenCardGoesBack(t *testing.T) {
	for name, joins := range map[string]func(*fakeHost){
		"on its network again": func(f *fakeHost) { f.joined = true },
		"joining it":           func(f *fakeHost) { f.joining = true },
		"not joining it yet":   func(*fakeHost) {},
	} {
		for way, back := range map[string]func(Radio, context.Context) error{
			"restore-wifi": Radio.Restore, "start-up": Radio.RestoreAbandoned,
		} {
			t.Run(name+", "+way, func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					f := takenBefore(t)
					joins(f)
					r := f.radio()
					r.GivenBack("wlan0")
					begun := time.Now()
					require.NoError(t, back(r, t.Context()))
					require.Zero(t, time.Since(begun))
					f.requireGivenBack(t)
				})
			})
		}
	}
}

// Whatever gave the card back, it is not taken again for half a minute.
func TestACardJustGivenBackIsNotTaken(t *testing.T) {
	for name, back := range map[string]func(*testing.T, *fakeHost) Radio{
		"after a capture": func(t *testing.T, f *fakeHost) Radio {
			r := f.radio()
			require.NoError(t, r.Restore(t.Context()))
			time.Sleep(restAfterGiveBack)
			lent, err := r.Enable(t.Context(), "wlan0")
			require.NoError(t, err)
			require.NoError(t, lent.GiveBack())
			return r
		},
		"the repair at start-up": func(t *testing.T, f *fakeHost) Radio {
			r := f.radio()
			require.NoError(t, r.RestoreAbandoned(t.Context()))
			return r
		},
		"a start that gives it back first": func(t *testing.T, f *fakeHost) Radio {
			r := f.radio()
			_, err := r.Enable(t.Context(), "wlan0")
			require.ErrorIs(t, err, wificapture.ErrReleased)
			return r
		},
		"restore-wifi, for this process's own": func(t *testing.T, f *fakeHost) Radio {
			require.NoError(t, f.radio().Restore(t.Context()))
			r := f.radio()
			_, err := r.Enable(t.Context(), "wlan0")
			require.NoError(t, err)
			require.NoError(t, f.radio().Restore(t.Context()))
			time.Sleep(time.Minute)
			require.Empty(t, r.Owed("wlan0"), "noticed now")
			return r
		},
		"restore-wifi, for an earlier one's": func(t *testing.T, f *fakeHost) Radio {
			r := f.radio()
			require.NotEmpty(t, r.Owed("wlan0"))
			require.NoError(t, f.radio().Restore(t.Context()))
			time.Sleep(time.Minute)
			require.Empty(t, r.Owed("wlan0"), "noticed now")
			return r
		},
		"the link by itself": func(t *testing.T, f *fakeHost) Radio {
			require.NoError(t, f.radio().Restore(t.Context()))
			f.up["wlan0"] = false
			r := f.radio()
			require.NoError(t, r.PutBack(t.Context(), "wlan0"))
			return r
		},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f := takenBefore(t)
				r := back(t, f)
				f.requireGivenBack(t)
				f.steps = nil
				require.Zero(t, r.Rest("wlan1"), "the other card")

				time.Sleep(29 * time.Second)
				_, err := r.Enable(t.Context(), "wlan0")
				require.ErrorIs(t, err, wificapture.ErrReleased)
				require.Empty(t, f.steps)
				time.Sleep(2 * time.Second)
				_, err = r.Enable(t.Context(), "wlan0")
				require.NoError(t, err)
			})
		})
	}
}

// A card that joins a network during a capture keeps it.
func TestTakeAgainLeavesACardOnItsNetwork(t *testing.T) {
	for name, joins := range map[string]func(*fakeHost){
		"on a network": func(f *fakeHost) { f.joined = true },
		"joining one":  func(f *fakeHost) { f.joining = true },
	} {
		t.Run(name, func(t *testing.T) {
			f := newFakeHost()
			lent, err := f.radio().Enable(t.Context(), "wlan0")
			require.NoError(t, err)
			f.up["wlan0"] = true
			joins(f)
			f.steps = nil
			require.ErrorIs(t, lent.TakeAgain(t.Context()), wificapture.ErrConnected)
			require.Empty(t, f.steps)
			require.NoError(t, lent.GiveBack())
			f.requireGivenBack(t)
		})
	}
}
