package wifihelper

import (
	"testing"
	"time"
)

func TestRejectionsBackOff(t *testing.T) {
	type step struct {
		at             time.Duration
		pid            int
		reason         string
		wantLog        bool
		wantSuppressed int
	}

	tests := []struct {
		name  string
		steps []step
	}{
		{
			name: "a retrying peer is logged once, then at doubling intervals",
			steps: []step{
				{at: 0, pid: 10, reason: "a", wantLog: true},
				{at: 5 * time.Second, pid: 10, reason: "a"},
				{at: 10 * time.Second, pid: 10, reason: "a"},
				{at: time.Minute, pid: 10, reason: "a", wantLog: true, wantSuppressed: 2},
				{at: 2 * time.Minute, pid: 10, reason: "a"},
				{at: 3 * time.Minute, pid: 10, reason: "a", wantLog: true, wantSuppressed: 1},
			},
		},
		{
			name: "a new peer or a new reason is logged at once",
			steps: []step{
				{at: 0, pid: 10, reason: "a", wantLog: true},
				{at: time.Second, pid: 11, reason: "a", wantLog: true},
				{at: 2 * time.Second, pid: 10, reason: "b", wantLog: true},
				{at: 3 * time.Second, pid: 10, reason: "a"},
			},
		},
		{
			name: "a peer quiet for longer than the longest wait starts over",
			steps: []step{
				{at: 0, pid: 10, reason: "a", wantLog: true},
				{at: 5 * time.Second, pid: 10, reason: "a"},
				{at: 2 * time.Hour, pid: 10, reason: "a", wantLog: true},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			start := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
			var now time.Time
			r := newRejections(func() time.Time { return now })

			for i, s := range tc.steps {
				now = start.Add(s.at)
				gotLog, gotSuppressed := r.record(s.pid, s.reason)
				if gotLog != s.wantLog || gotSuppressed != s.wantSuppressed {
					t.Fatalf("step %d: record = (%v, %d), want (%v, %d)",
						i, gotLog, gotSuppressed, s.wantLog, s.wantSuppressed)
				}
			}
		})
	}
}

func TestRejectionsWaitStopsGrowingAtTheMaximum(t *testing.T) {
	start := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	now := start
	r := newRejections(func() time.Time { return now })

	r.record(10, "a")
	for range 20 {
		now = now.Add(rejectionMaxRepeat)
		if ok, _ := r.record(10, "a"); !ok {
			t.Fatalf("at %v: not logged after waiting the maximum", now.Sub(start))
		}
	}
}
