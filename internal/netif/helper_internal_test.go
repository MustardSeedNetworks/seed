// SPDX-License-Identifier: BUSL-1.1

package netif

import (
	"errors"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/ifaddress"
)

// The helper goes back itself, so its answer says what became of the interface.
func TestWhatTheHelpersAnswerMeans(t *testing.T) {
	t.Parallel()
	for code, want := range map[ifaddress.CodeError]error{
		ifaddress.ErrInvalid:       ErrInvalidConfig,
		ifaddress.ErrUndone:        ErrPutBack,
		ifaddress.ErrNoAddress:     ErrPutBack,
		ifaddress.ErrFailed:        ErrNotPutBack,
		ifaddress.ErrNoHelper:      ErrNotPossible,
		ifaddress.ErrTrialRunning:  ErrNotPossible,
		ifaddress.ErrFixedBySystem: ErrNotPossible,
	} {
		err := outcomeOf(code)
		if !errors.Is(err, want) || !errors.Is(err, code) {
			t.Errorf("%s became %v", code, err)
		}
		// Nothing is put back a second time.
		m := &Manager{applier: failing{err}, snapshotter: failing{err}}
		if got := m.ConfigureDHCP("seed0"); !errors.Is(got, want) || got.Error() != err.Error() {
			t.Errorf("%s: the change failed with %v, want %v", code, got, err)
		}
	}
	if err := outcomeOf(nil); err != nil {
		t.Error(err)
	}
}

type failing struct{ err error }

func (failing) Snapshot(string) (*savedConfig, error) { return nil, errNothingToRestore }
func (failing) Settings(string) (Settings, error)     { return Settings{}, nil }
func (failing) Restore(string, *savedConfig) error    { return errUnexpectedWrite }
func (failing) SetMTU(string, int) error              { return errUnexpectedWrite }
func (f failing) Apply(string, *StaticIPConfig) error { return f.err }
func (f failing) DHCP(string) error                   { return f.err }
func (f failing) AskHelper(ifaddress.Request) error   { return f.err }
