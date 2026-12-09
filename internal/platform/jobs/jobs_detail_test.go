package jobs_test

import (
	"context"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/platform/jobs"
)

type phase struct {
	Phase string
	Mbps  float64
}

// A detailed kind's structured progress reaches the stream while it runs, and
// the job's end clears it: the result is what remains.
func TestDetailIsPublishedWhileRunningAndClearedAtTheEnd(t *testing.T) {
	t.Parallel()

	f := newFixture(t, jobs.Config{})
	release := make(chan struct{})
	if err := f.runner.RegisterDetailed("measure", func(
		_ context.Context, _ any, report func(float64), detail func(any),
	) (any, error) {
		report(0.5)
		detail(phase{Phase: "download", Mbps: 412})
		<-release
		return "done", nil
	}); err != nil {
		t.Fatalf("RegisterDetailed: %v", err)
	}
	running := f.watch(t, jobs.StateRunning)
	succeeded := f.watch(t, jobs.StateSucceeded)

	id, err := f.runner.Submit("measure", nil)
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}
	deadline := time.After(5 * time.Second)
	for seen := false; !seen; {
		select {
		case j := <-running:
			if d, ok := j.Detail.(phase); ok && j.ID == id {
				if d.Phase != "download" || d.Mbps != 412 || j.Progress != 0.5 {
					t.Fatalf("progress event = %+v, want download at 412 Mbps, half done", j)
				}
				seen = true
			}
		case <-deadline:
			t.Fatal("no progress event carried the detail")
		}
	}
	if j, _ := f.runner.Get(id); j.Detail == nil {
		t.Fatal("Get lost the running job's detail")
	}

	close(release)
	if end := awaitJob(t, succeeded, id); end.Detail != nil {
		t.Fatalf("finished job still carries detail %+v", end.Detail)
	}
}

// Without a store the newest succeeded job of a kind comes from memory, and a
// job owned by another client is not offered.
func TestLatestSucceededFromMemory(t *testing.T) {
	t.Parallel()

	f := newFixture(t, jobs.Config{Retention: time.Hour})
	if err := f.runner.Register("speedtest", func(_ context.Context, p any, _ func(float64)) (any, error) {
		return p, nil
	}); err != nil {
		t.Fatalf("Register: %v", err)
	}
	succeeded := f.watch(t, jobs.StateSucceeded)
	run := func(client, params string) {
		id, err := f.runner.SubmitFor(client, "speedtest", params)
		if err != nil {
			t.Fatalf("Submit: %v", err)
		}
		awaitJob(t, succeeded, id)
	}

	if _, ok := f.runner.LatestSucceeded("speedtest", "a"); ok {
		t.Fatal("a kind that never ran has a latest job")
	}
	run("", "first")
	time.Sleep(time.Millisecond)
	run("", "second")
	time.Sleep(time.Millisecond)
	run("b", "other client")

	j, ok := f.runner.LatestSucceeded("speedtest", "a")
	if !ok || j.Result != "second" {
		t.Fatalf("latest = %+v (%v), want the second unowned run", j, ok)
	}
}
