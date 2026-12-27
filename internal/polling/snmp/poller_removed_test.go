package snmp_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/polling"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp"
	"github.com/MustardSeedNetworks/seed/internal/scheduler"
)

// slowCollector waits until its poll is ended.
type slowCollector struct{ began, ended chan struct{} }

func (*slowCollector) Name() string { return "slow" }

func (c *slowCollector) Collect(ctx context.Context, _ snmp.Target, _ snmp.ResolvedCredentials) error {
	c.began <- struct{}{}
	<-ctx.Done()
	c.ended <- struct{}{}
	return ctx.Err()
}

// A target that is no longer polled may be another device's address, so a poll that is
// under way ends, and says nothing about the target.
func TestPoller_Reload_EndsThePollOfARemovedTarget(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := &fakeStorage{targets: []*polling.Target{
			{
				ID:              "a",
				CredentialsID:   "cred-1",
				IPAddress:       "192.0.2.1",
				PollIntervalSec: 60,
				Enabled:         true,
				CollectorChain:  []string{"slow"},
			},
		}}
		p := snmp.NewPoller(store, scheduler.New(time.Second), nil)
		p.SetCredentialResolver(testResolver(t))
		slow := &slowCollector{began: make(chan struct{}), ended: make(chan struct{})}
		p.RegisterCollector(slow)
		if err := p.Start(t.Context()); err != nil {
			t.Fatal(err)
		}
		<-slow.began
		target := store.targets
		store.targets = nil
		if err := p.Reload(t.Context()); err != nil {
			t.Fatal(err)
		}
		<-slow.ended
		synctest.Wait()
		if len(store.updates) != 0 {
			t.Errorf("recorded %v", store.updates)
		}

		store.targets = target
		if err := p.Reload(t.Context()); err != nil {
			t.Fatal(err)
		}
		<-slow.began
		go func() { <-slow.ended }()
		if err := p.Stop(t.Context()); err != nil {
			t.Fatal(err)
		}
	})
}

// The same for a target that rests, without a look into the storage. It stays due.
func TestPoller_EndResting_NeedsNoStorage(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := &fakeStorage{targets: []*polling.Target{{
			ID: "a", CredentialsID: "cred-1", IPAddress: "192.0.2.1",
			PollIntervalSec: 60, Enabled: true, CollectorChain: []string{"slow"},
		}}}
		p := snmp.NewPoller(store, scheduler.New(time.Second), nil)
		p.SetCredentialResolver(testResolver(t))
		var rests atomic.Bool
		p.SetRests(func(*polling.Target) bool { return rests.Load() })
		slow := &slowCollector{began: make(chan struct{}), ended: make(chan struct{})}
		p.RegisterCollector(slow)
		if err := p.Start(t.Context()); err != nil {
			t.Fatal(err)
		}
		<-slow.began
		p.EndResting() // it does not rest
		synctest.Wait()

		store.listErr = errors.New("the database is locked")
		rests.Store(true)
		p.EndResting()
		<-slow.ended
		time.Sleep(10 * time.Minute)
		select {
		case <-slow.began:
			t.Fatal("polled while it rests")
		default:
		}
		if len(store.updates) != 0 {
			t.Errorf("recorded %v", store.updates)
		}
		if err := p.PollNow(t.Context(), store.targets[0]); !errors.Is(err, snmp.ErrResting) {
			t.Errorf("PollNow: %v", err)
		}

		rests.Store(false)
		<-slow.began
		go func() { <-slow.ended }()
		if err := p.Stop(t.Context()); err != nil {
			t.Fatal(err)
		}
	})
}
