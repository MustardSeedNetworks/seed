package enumerate_test

import (
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/discovery/enumerate"
)

func TestSweepConfigDefaults(t *testing.T) {
	def := enumerate.DefaultSweepConfig()
	if def.Workers <= 0 {
		t.Errorf("default workers = %d, want > 0", def.Workers)
	}
	if def.JitterMin != 0 || def.JitterMax != 0 {
		t.Errorf("default jitter = %v..%v, want no jitter", def.JitterMin, def.JitterMax)
	}

	polite := enumerate.PoliteSweepConfig()
	// The polite profile exists to be gentler on an IDS, so it must actually
	// differ: fewer workers and non-zero jitter, with a usable range.
	if polite.Workers >= def.Workers {
		t.Errorf("polite workers = %d, want fewer than default %d", polite.Workers, def.Workers)
	}
	if polite.JitterMax <= 0 {
		t.Errorf("polite JitterMax = %v, want > 0", polite.JitterMax)
	}
	if polite.JitterMin > polite.JitterMax {
		t.Errorf("polite jitter range inverted: %v..%v", polite.JitterMin, polite.JitterMax)
	}
}
