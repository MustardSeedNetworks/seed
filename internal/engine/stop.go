package engine

import (
	"context"
	"fmt"
	"time"
)

// StopTimeout is how long one part of the daemon gets to stop. A normal stop
// takes milliseconds; one that takes longer is left running, so that the parts
// after it, the database last, still stop in good order.
const StopTimeout = 2 * time.Second

// StopWithin runs stop and waits for it to return, but no longer than
// [StopTimeout] and not past ctx. The context stop gets ends at the same time.
func StopWithin(ctx context.Context, stop func(context.Context) error) error {
	ctx, cancel := context.WithTimeout(ctx, StopTimeout)
	stopped := make(chan error, 1)
	go func() {
		defer cancel()
		stopped <- stop(ctx)
	}()
	select {
	case err := <-stopped:
		return err
	case <-ctx.Done():
	}
	// stop ends ctx as it returns, so both may be ready.
	select {
	case err := <-stopped:
		return err
	default:
		return fmt.Errorf("still running, left behind: %w", ctx.Err())
	}
}
