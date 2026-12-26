package wifi

import (
	"errors"
	"fmt"
	"testing"
	"time"
)

// Results of an earlier scan are passed on with their age, up to a limit.
func TestScannerWithoutANewScan(t *testing.T) {
	recent, old := time.Now().Add(-maxResultAge/2), time.Now().Add(-2*maxResultAge)
	s := NewScanner("wlan0")
	s.platform = func(string, Helper) ([]*ScannedNetwork, error) {
		return []*ScannedNetwork{
			{BSSID: "00:00:5E:00:53:01", LastSeen: recent},
			{BSSID: "00:00:5E:00:53:02", LastSeen: old},
			{BSSID: "00:00:5E:00:53:03"}, // age unknown
		}, fmt.Errorf("%w on wlan0", ErrNotScanned)
	}
	got, err := s.Scan()
	if !errors.Is(err, ErrNotScanned) || len(got) != 2 ||
		!got[0].LastSeen.Equal(recent) || !got[1].LastSeen.IsZero() {
		t.Errorf("Scan = %d networks, %v; want the recent one and the one of unknown age", len(got), err)
	}
	if n := len(s.GetCachedNetworks()); n != 2 || !s.GetLastScanTime().IsZero() {
		t.Errorf("%d networks kept, scanned at %v; want 2, and no scan", n, s.GetLastScanTime())
	}

	s.platform = func(string, Helper) ([]*ScannedNetwork, error) {
		return []*ScannedNetwork{{BSSID: "00:00:5E:00:53:01"}}, nil
	}
	got, err = s.Scan()
	if err != nil || len(got) != 1 || !got[0].LastSeen.IsZero() || s.GetLastScanTime().IsZero() {
		t.Errorf("Scan = %v, %v at %v; want one of unknown age, and a scan", got, err, s.GetLastScanTime())
	}
}
