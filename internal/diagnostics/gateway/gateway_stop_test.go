package gateway_test

import (
	"context"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/diagnostics/gateway"
)

// silent is reserved for documentation, so nothing answers there.
const silent = "192.0.2.1"

func TestATestEndsWithItsContext(t *testing.T) {
	t.Parallel()
	tester := gateway.NewTester(gateway.DefaultThresholds())
	t.Cleanup(tester.Close)
	if tester.TesterGetPinger() == nil {
		t.Skip("no ICMP socket here")
	}
	tester.SetGateway(silent)
	ctx, cancel := context.WithCancel(t.Context())
	time.AfterFunc(100*time.Millisecond, cancel)
	begun := time.Now()
	if stats := tester.Test(ctx); stats != nil {
		t.Errorf("a test that was cut off returned %+v", stats)
	}
	if took := time.Since(begun); took > time.Second {
		t.Errorf("it ended %v after it began", took)
	}
	if stats := tester.GetStats(); stats != nil && stats.Sent > 0 {
		t.Errorf("a test that was cut off was kept: %+v", stats)
	}
}

func TestStopContinuousEndsATestInProgress(t *testing.T) {
	t.Parallel()
	tester := gateway.NewTester(gateway.DefaultThresholds())
	t.Cleanup(tester.Close)
	if tester.TesterGetPinger() == nil {
		t.Skip("no ICMP socket here")
	}
	tester.SetGateway(silent)
	tester.StartContinuous(time.Hour, func(stats *gateway.PingStats) { t.Errorf("reported %+v", stats) })
	time.Sleep(100 * time.Millisecond)
	begun := time.Now()
	tester.StopContinuous()
	if took := time.Since(begun); took > time.Second {
		t.Errorf("stopping took %v", took)
	}
}
