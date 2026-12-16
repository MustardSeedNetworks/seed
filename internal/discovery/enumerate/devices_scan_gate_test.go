package enumerate_test

import (
	"errors"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/discovery/enumerate"
)

// A sweep asks the gate about its own interface before it sends anything,
// and a refusal is what Scan returns; the next sweep is not blocked by it.
func TestScanAsksTheGateFirst(t *testing.T) {
	iface := loopbackName(t)
	dd := enumerate.NewDeviceDiscovery(iface)
	refused := errors.New("not approved")
	var asked []string
	dd.SetScanGate(func(name string) error {
		asked = append(asked, name)
		return refused
	})

	for range 2 {
		if err := dd.Scan(t.Context()); !errors.Is(err, refused) {
			t.Fatalf("Scan = %v, want the gate's refusal", err)
		}
	}
	if len(asked) != 2 || asked[0] != iface {
		t.Fatalf("gate asked about %v, want %s twice", asked, iface)
	}
	if dd.IsScanning() {
		t.Fatal("a refused sweep left the discovery marked as scanning")
	}
}
