package app

import "testing"

func TestLowDisk(t *testing.T) {
	t.Parallel()
	const gib = 1 << 30
	tests := []struct {
		name        string
		free, total uint64
		dbBytes     int64
		want        bool
	}{
		{"large disk, 15% free", 150 * gib, 1000 * gib, 0, false},
		{"large disk, 9% free", 90 * gib, 1000 * gib, 0, true},
		{"small disk, 20% free but under 1 GiB", 800 << 20, 4 * gib, 0, true},
		{"small disk, 1.5 GiB free", 3 * gib / 2, 8 * gib, 0, false},
		{"full", 0, 24 * gib, 0, true},
		{"no room to rebuild the database", 15 * gib, 100 * gib, 15 * gib, true},
		{"room to rebuild the database", 17 * gib, 100 * gib, 15 * gib, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := lowDisk(tt.free, tt.total, tt.dbBytes); got != tt.want {
				t.Errorf("lowDisk(%d, %d, %d) = %v, want %v", tt.free, tt.total, tt.dbBytes, got, tt.want)
			}
		})
	}
}
