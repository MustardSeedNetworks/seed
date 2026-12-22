package snmp

import "math"

// Counter32Delta returns how far a Counter32 advanced between two readings,
// each taken alongside the agent's sysUpTime. It reports false when no delta
// is meaningful: sysUpTime went backwards, so the agent re-initialized between
// the readings and its counters restarted (an RFC 2863 counter
// discontinuity), or a reading does not fit in 32 bits. A smaller current
// value while sysUpTime advanced is one wrap through 2^32.
func Counter32Delta(prev, cur uint64, prevUpTime, curUpTime uint32) (uint64, bool) {
	if curUpTime < prevUpTime || prev > math.MaxUint32 || cur > math.MaxUint32 {
		return 0, false
	}
	if cur >= prev {
		return cur - prev, true
	}
	return math.MaxUint32 - prev + cur + 1, true
}

// EventCounterDelta returns how far a Counter32 of errors, discards or other
// events advanced between two readings. Such a counter would need 2^32
// events in one polling interval to wrap, so unlike [Counter32Delta] a
// smaller current value is a reset, not a wrap: an agent that clears an
// interface's counters without moving sysUpTime or
// ifCounterDiscontinuityTime (net-snmp, #3004) would otherwise read as about
// 4.29e9 events. It reports false for that, for a sysUpTime that went
// backwards, and for a reading that does not fit in 32 bits.
func EventCounterDelta(prev, cur uint64, prevUpTime, curUpTime uint32) (uint64, bool) {
	if curUpTime < prevUpTime || prev > math.MaxUint32 || cur > math.MaxUint32 || cur < prev {
		return 0, false
	}
	return cur - prev, true
}
