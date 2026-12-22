package observation_test

import (
	"testing"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/polling/observation"
)

func TestSinceFloorsAtTheRetentionWindow(t *testing.T) {
	now := time.Date(2026, 12, 21, 18, 0, 0, 0, time.UTC)
	floor := now.AddDate(0, 0, -observation.RetentionDays)
	tests := []struct {
		name      string
		highWater time.Time
		want      time.Time
	}{
		{"a zero high-water floors", time.Time{}, floor},
		{"a high-water older than the window floors", now.AddDate(0, 0, -30), floor},
		{"a recent high-water is kept", now.Add(-time.Minute), now.Add(-time.Minute)},
		{"the floor itself is kept", floor, floor},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			opts := observation.Since("arp", tt.highWater, now, 500)
			if got := opts.Bound(); !got.Equal(tt.want) {
				t.Errorf("Bound() = %v, want %v", got, tt.want)
			}
			if opts.Kind() != "arp" || opts.Limit() != 500 {
				t.Errorf("Kind, Limit = %q, %d; want arp, 500", opts.Kind(), opts.Limit())
			}
		})
	}
}

func TestAfterEmptyScanNeverMovesTheMarkBack(t *testing.T) {
	now := time.Date(2026, 12, 21, 18, 0, 0, 0, time.UTC)
	recent := now.Add(-time.Minute)
	for name, highWater := range map[string]time.Time{"zero": {}, "a week old": now.AddDate(0, 0, -7)} {
		mark := observation.AfterEmptyScan(highWater, now)
		if !mark.After(now.AddDate(0, 0, -1)) || !mark.Before(now) {
			t.Errorf("%s: mark = %v, want within the day before %v", name, mark, now)
		}
	}
	if mark := observation.AfterEmptyScan(recent, now); !mark.Equal(recent) {
		t.Errorf("mark = %v, want the later mark %v kept", mark, recent)
	}
}

func TestZeroListOptionsHasNoBound(t *testing.T) {
	if !(observation.ListOptions{}).Bound().IsZero() {
		t.Error("the zero ListOptions reports a bound")
	}
}
