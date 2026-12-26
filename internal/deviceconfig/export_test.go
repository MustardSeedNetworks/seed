package deviceconfig

import "time"

// SetClock replaces the clock in tests.
func (s *Service) SetClock(now func() time.Time) { s.now = now }

// SetReloadPace shortens the wait for a reloaded device in tests.
func (p *Pushes) SetReloadPace(window, poll time.Duration) {
	p.reloadWindow, p.reloadPoll = window, poll
}
