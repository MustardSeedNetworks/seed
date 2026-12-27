package enumerate

import (
	"cmp"
	"maps"
)

// turns has when each address was asked last, counted in questions, for a sweep that may
// not ask everybody.
type turns[K comparable] struct {
	last  map[K]int
	count int
	cut   map[K]bool // whose last question the end of the scan cut short
}

// ended takes in which of the questions were finished. An address whose question was cut
// short comes first next time, but not twice in a row: if no question can be finished, the
// others are asked all the same.
func (t *turns[K]) ended(asked []K, finished map[K]bool) {
	if t.cut == nil {
		t.cut = map[K]bool{}
	}
	for _, addr := range asked {
		if finished[addr] || t.cut[addr] {
			delete(t.cut, addr)
			continue
		}
		t.cut[addr] = true
		t.last[addr] = -1
	}
}

func (t *turns[K]) took(key K) {
	if t.last == nil {
		t.last = map[K]int{}
	}
	t.count++
	t.last[key] = t.count
}

// longestAgo orders addresses: those never asked come first.
func (t *turns[K]) longestAgo(a, b K) int { return cmp.Compare(t.last[a], t.last[b]) }

// forget drops the turns that keep does not want.
func (t *turns[K]) forget(keep func(K) bool) {
	maps.DeleteFunc(t.last, func(key K, _ int) bool { return !keep(key) })
}
