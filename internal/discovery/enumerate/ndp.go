package enumerate

import "time"

// NDPNeighbor represents an IPv6 neighbor.
type NDPNeighbor struct {
	IPv6     string
	MAC      string
	IsRouter bool
	State    string // NUD state: REACHABLE, STALE, DELAY, PROBE, etc.
	LastSeen time.Time
}
