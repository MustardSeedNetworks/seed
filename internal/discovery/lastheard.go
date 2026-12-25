package discovery

import "time"

// LastHeard is when a device was last heard, given the time known so far and that
// of another report, which may be older or missing. A known time after now comes
// from a clock that was wrong, and gives way.
func LastHeard(known, reported, now time.Time) time.Time {
	if reported.IsZero() || known.After(reported) && !known.After(now) {
		return known
	}
	return reported
}
