//go:build unix && cgo

package pcap_test

import (
	"os"
	"runtime"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/capture/pcap"
	"github.com/MustardSeedNetworks/seed/internal/dhcp"
)

// TestDHCPMonitorStartStop is here because the tests of the dhcp package do not link libpcap.
func TestDHCPMonitorStartStop(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("packet capture needs root")
	}
	loopback := "lo0"
	if runtime.GOOS == "linux" {
		loopback = "lo"
	}
	monitor := dhcp.NewMonitor(loopback, dhcp.WithCapture(pcap.New()))

	if err := monitor.Start(); err != nil {
		t.Fatalf("start: %v", err)
	}
	if !monitor.IsRunning() {
		t.Error("not running after Start")
	}
	if err := monitor.Start(); err != nil {
		t.Errorf("a second Start: %v", err)
	}
	monitor.Stop()
	if monitor.IsRunning() {
		t.Error("still running after Stop")
	}
}
