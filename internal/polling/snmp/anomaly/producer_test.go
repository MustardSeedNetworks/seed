package snmpanomaly_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/anomaly"
	snmpanomaly "github.com/MustardSeedNetworks/seed/internal/polling/snmp/anomaly"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/collectors/stp"
)

type recordingStore struct {
	mu   sync.Mutex
	recs []anomaly.Record
}

func (s *recordingStore) Upsert(_ context.Context, recs []anomaly.Record) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.recs = append(s.recs, recs...)
	return nil
}

func (*recordingStore) MarkResolved(context.Context, []string, time.Time) error { return nil }
func (*recordingStore) LoadActive(context.Context) ([]anomaly.Record, error)    { return nil, nil }

func (s *recordingStore) records() []anomaly.Record {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]anomaly.Record(nil), s.recs...)
}

func newProducer(t *testing.T) (*snmpanomaly.Producer, *recordingStore) {
	t.Helper()
	cat, err := anomaly.NewCatalog(snmpanomaly.Defs()...)
	require.NoError(t, err)
	store := &recordingStore{}
	p, err := snmpanomaly.New(anomaly.NewCoordinator(anomaly.NewEngine(cat), store), nil)
	require.NoError(t, err)
	return p, store
}

func stpObs(n uint32) stp.Observation {
	return stp.Observation{TargetID: "t1", ObservedAt: time.Now(), TopologyChanges: n}
}

// A licence below the poller's tier never starts the producer, so what the
// poller hands it must go nowhere.
func TestProducerRaisesNothingUntilStarted(t *testing.T) {
	t.Parallel()
	p, store := newProducer(t)
	ctx := context.Background()
	p.ObserveSTP(ctx, stpObs(1))
	p.ObserveSTP(ctx, stpObs(2))
	require.Empty(t, store.records())
}

func TestProducerPersistsUnderTheSNMPSource(t *testing.T) {
	t.Parallel()
	p, store := newProducer(t)
	ctx := context.Background()
	require.NoError(t, p.Start(ctx))
	t.Cleanup(func() { require.NoError(t, p.Stop(context.Background())) })

	p.ObserveSTP(ctx, stpObs(1))
	p.ObserveSTP(ctx, stpObs(2))
	recs := store.records()
	require.Len(t, recs, 1)
	require.Equal(t, anomaly.SourceSNMP, recs[0].Source)
	require.Equal(t, snmpanomaly.DefSTPTopologyChange, recs[0].Anomaly.DefKey)
}
