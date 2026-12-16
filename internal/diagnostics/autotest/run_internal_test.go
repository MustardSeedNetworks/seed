package autotest

import (
	"context"
	"time"
)

// RunWithStageTimeout is Run with a shorter stage bound, so a test can watch
// a stage run out its time without waiting stageTimeout.
func RunWithStageTimeout(
	ctx context.Context, iface string, req Spec, stages []Stage, report func(float64), timeout time.Duration,
) *Report {
	return run(ctx, iface, req, stages, report, timeout)
}
