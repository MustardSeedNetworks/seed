package engine_test

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/engine"
)

func TestStopWithinLeavesAHungPartBehind(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		release := make(chan struct{})
		defer close(release)
		start := time.Now()
		err := engine.StopWithin(t.Context(), func(context.Context) error {
			<-release
			return nil
		})
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("StopWithin = %v, want %v", err, context.DeadlineExceeded)
		}
		if took := time.Since(start); took != engine.StopTimeout {
			t.Errorf("StopWithin took %v, want %v", took, engine.StopTimeout)
		}
	})
}

func TestStopWithinReturnsWhatStopReturns(t *testing.T) {
	want := errors.New("flush failed")
	if err := engine.StopWithin(t.Context(), func(context.Context) error { return want }); !errors.Is(err, want) {
		t.Errorf("StopWithin = %v, want %v", err, want)
	}
}

// hungEngine never finishes stopping and does not look at its context.
type hungEngine struct{ release chan struct{} }

func (hungEngine) Name() string                { return "hung" }
func (hungEngine) Start(context.Context) error { return nil }
func (e hungEngine) Stop(context.Context) error {
	<-e.release
	return nil
}

func TestRegistryStopsTheEnginesAfterAHungOne(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		release := make(chan struct{})
		defer close(release)
		r := engine.NewRegistry(silentLogger())
		first := &fakeEngine{name: "first"} // stops last
		for _, e := range []engine.Engine{first, hungEngine{release}} {
			if err := r.Register(e); err != nil {
				t.Fatalf("Register: %v", err)
			}
		}
		if err := r.Start(t.Context()); err != nil {
			t.Fatalf("Start: %v", err)
		}
		if err := r.Stop(t.Context()); !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("Stop = %v, want %v", err, context.DeadlineExceeded)
		}
		if first.stops != 1 {
			t.Errorf("the engine after the hung one was stopped %d times, want 1", first.stops)
		}
	})
}
