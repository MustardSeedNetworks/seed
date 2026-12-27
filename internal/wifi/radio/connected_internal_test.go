package radio

import (
	"testing"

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

// A card that an earlier version took off its network goes back to it, and is not
// taken a second time while it joins, or before anything says that it does.
func TestATakenCardGoesBackAndIsNotTakenAgain(t *testing.T) {
	for name, joins := range map[string]func(*fakeHost){
		"on its network again": func(f *fakeHost) { f.joined = true },
		"joining it":           func(f *fakeHost) { f.joining = true },
		"not joining it yet":   func(*fakeHost) {},
	} {
		t.Run(name, func(t *testing.T) {
			for way, back := range map[string]func(*fakeHost) error{
				"restore-wifi": func(f *fakeHost) error { return f.radio().Restore(t.Context()) },
				"start-up":     func(f *fakeHost) error { return f.radio().RestoreAbandoned(t.Context()) },
				"a new capture": func(f *fakeHost) error {
					_, err := f.radio().Enable(t.Context(), "wlan0")
					require.ErrorIs(t, err, wificapture.ErrConnected)
					return nil
				},
			} {
				f := newFakeHost()
				_, err := f.radio().Enable(t.Context(), "wlan0")
				require.NoError(t, err)
				joins(f)
				f.steps = nil
				require.NoError(t, back(f), way)
				f.requireGivenBack(t)
				require.NotContains(t, f.steps, "wlan0 up=false", way)
			}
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
