package wifihelper

import (
	"sync"
	"time"
)

const (
	// rejectionFirstRepeat is how long a rejection already logged stays quiet
	// before it is logged again; each repeat doubles it up to rejectionMaxRepeat.
	// A refused helper reconnects every few seconds for as long as it runs.
	rejectionFirstRepeat = time.Minute
	rejectionMaxRepeat   = time.Hour
	rejectionGrowth      = 2
)

type rejectionKey struct {
	pid    int
	reason string
}

type rejectionState struct {
	next       time.Time
	wait       time.Duration
	suppressed int
	lastSeen   time.Time
}

// rejections decides which refused helper connections are worth a log line:
// the first from each peer and reason, then repeats at doubling intervals.
type rejections struct {
	mu   sync.Mutex
	now  func() time.Time
	seen map[rejectionKey]*rejectionState
}

func newRejections(now func() time.Time) *rejections {
	return &rejections{now: now, seen: make(map[rejectionKey]*rejectionState)}
}

// record notes one rejection. It reports whether to log it and, when it does,
// how many identical rejections were left unlogged since the last line.
func (r *rejections) record(pid int, reason string) (bool, int) {
	r.mu.Lock()
	defer r.mu.Unlock()

	now := r.now()
	for k, st := range r.seen {
		if now.Sub(st.lastSeen) > rejectionMaxRepeat {
			delete(r.seen, k)
		}
	}

	key := rejectionKey{pid: pid, reason: reason}
	st, ok := r.seen[key]
	if !ok {
		r.seen[key] = &rejectionState{next: now.Add(rejectionFirstRepeat), wait: rejectionFirstRepeat, lastSeen: now}
		return true, 0
	}

	st.lastSeen = now
	if now.Before(st.next) {
		st.suppressed++
		return false, 0
	}

	suppressed := st.suppressed
	st.suppressed = 0
	st.wait = min(rejectionGrowth*st.wait, rejectionMaxRepeat)
	st.next = now.Add(st.wait)
	return true, suppressed
}
