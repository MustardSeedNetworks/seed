package enumerate

import (
	"cmp"
	"maps"
	"net/netip"
)

// turns has when each address was asked last, counted in questions, for a sweep that may
// not ask everybody.
type turns struct {
	last  map[netip.Addr]int
	count int
	cut   map[netip.Addr]bool // whose last question the end of the scan cut short
}

// ended takes in which of the questions were finished. An address whose question was cut
// short comes first next time, but not twice in a row: if no question can be finished, the
// others are asked all the same.
func (t *turns) ended(asked []netip.Addr, finished map[netip.Addr]bool) {
	if t.cut == nil {
		t.cut = map[netip.Addr]bool{}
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

func (t *turns) took(addr netip.Addr) {
	if t.last == nil {
		t.last = map[netip.Addr]int{}
	}
	t.count++
	t.last[addr] = t.count
}

// longestAgo orders addresses: those never asked come first.
func (t *turns) longestAgo(a, b netip.Addr) int { return cmp.Compare(t.last[a], t.last[b]) }

// forget drops the turns of the addresses that are not in keep.
func (t *turns) forget(keep map[netip.Addr]string) {
	maps.DeleteFunc(t.last, func(addr netip.Addr, _ int) bool {
		_, kept := keep[addr]
		return !kept
	})
}
