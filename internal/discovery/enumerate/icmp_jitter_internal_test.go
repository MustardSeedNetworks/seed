package enumerate

import (
	"testing"
	"time"
)

func TestCalculateJitterStaysInRange(t *testing.T) {
	tests := []struct {
		name     string
		min, max time.Duration
	}{
		{"no jitter", 0, 0},
		{"fixed delay", 5 * time.Millisecond, 5 * time.Millisecond},
		{"inverted range falls back to min", 9 * time.Millisecond, 3 * time.Millisecond},
		{"range", 2 * time.Millisecond, 20 * time.Millisecond},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &SweepConfig{JitterMin: tt.min, JitterMax: tt.max}
			for range 200 {
				got := calculateJitter(cfg)
				if got < tt.min {
					t.Fatalf("jitter %v below min %v", got, tt.min)
				}
				if tt.max > tt.min && got >= tt.max {
					t.Fatalf("jitter %v not below max %v", got, tt.max)
				}
				if tt.max <= tt.min && got != tt.min {
					t.Fatalf("jitter %v, want %v", got, tt.min)
				}
			}
		})
	}
}
