package api_test

import (
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/diagnostics/export"
)

const (
	onDemand   = "an on-demand job; its result is read from the job"
	notResult  = "not a test result"
	ownFeature = "a licensed view with its own API"
	liveRead   = "a live read of this host, not a test result"
)

// exportedCards maps each dashboard card in ui/src/components/cards to the
// export.Cards keys that carry its data. docs/EXPORT.md lists the same split.
func exportedCards() map[string][]string {
	return map[string][]string{
		"Cable":            {"cable"},
		"Dns":              {"dns"},
		"Gateway":          {"gateway"},
		"HealthCheck":      {"healthChecks"},
		"Link":             {"link"},
		"Network":          {"ipConfig"},
		"NetworkDiscovery": {"devices"},
		"Performance":      {"speedtest", "iperf"},
		"PublicIp":         {"publicIp"},
		"Switch":           {"switch", "vlan"},
		"WiFi":             {"wifi"},
	}
}

// excludedCards says why each remaining card is not in the export.
func excludedCards() map[string]string {
	return map[string]string{
		"Base":              "the wrapper the other cards use",
		"Bluetooth":         onDemand,
		"Bonjour":           onDemand,
		"DeviceAnomalies":   ownFeature,
		"DriverStats":       liveRead,
		"DscpCheck":         onDemand,
		"GuestNetworkAudit": onDemand,
		"InsecurePortScan":  onDemand,
		"LogViewer":         notResult,
		"Mfa":               notResult,
		"MultiPath":         onDemand,
		"MulticastListen":   onDemand,
		"NeighbourCache":    liveRead,
		"PacketCapture":     "the capture is its own download",
		"PathDiscovery":     onDemand,
		"PathMTU":           onDemand,
		"PathMonitor":       onDemand,
		"Reports":           notResult,
		"ScheduledReports":  notResult,
		"SlaDashboard":      ownFeature,
		"SystemHealth":      liveRead,
	}
}

// TestExportCoversEveryCard fails when a dashboard card is neither exported
// nor excluded with a reason, so a new one cannot be left out silently (#97).
func TestExportCoversEveryCard(t *testing.T) {
	entries, err := os.ReadDir("../../ui/src/components/cards")
	if err != nil {
		t.Fatal(err)
	}
	exports, exclusions := exportedCards(), excludedCards()
	var cards []string
	for _, e := range entries {
		if name, ok := strings.CutSuffix(e.Name(), "Card.tsx"); ok {
			cards = append(cards, name)
		}
	}
	for _, card := range cards {
		_, exported := exports[card]
		_, excluded := exclusions[card]
		if exported == excluded {
			t.Errorf("%sCard must be in exactly one of exportedCards and excludedCards", card)
		}
	}
	if got := len(exports) + len(exclusions); got != len(cards) {
		t.Errorf("the lists name %d cards, the dashboard has %d: remove the stale entries", got, len(cards))
	}

	var listed []string
	for _, keys := range exports {
		listed = append(listed, keys...)
	}
	var sent []string
	for field := range reflect.TypeFor[export.Cards]().Fields() {
		key, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		sent = append(sent, key)
	}
	slices.Sort(listed)
	slices.Sort(sent)
	if !slices.Equal(listed, sent) {
		t.Errorf("exported card keys\n listed: %v\nexport: %v", listed, sent)
	}
}
