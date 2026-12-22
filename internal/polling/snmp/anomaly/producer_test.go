package snmpanomaly_test

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/anomaly"
	"github.com/MustardSeedNetworks/seed/internal/polling/observation"
	snmpanomaly "github.com/MustardSeedNetworks/seed/internal/polling/snmp/anomaly"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/collectors/iftable"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/collectors/stp"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/sink"
)

type recordingStore struct {
	mu       sync.Mutex
	recs     []anomaly.Record
	resolved []string
	active   []anomaly.Record
}

func (s *recordingStore) Upsert(_ context.Context, recs []anomaly.Record) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.recs = append(s.recs, recs...)
	return nil
}

func (s *recordingStore) MarkResolved(_ context.Context, ids []string, _ time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.resolved = append(s.resolved, ids...)
	return nil
}

func (s *recordingStore) LoadActive(context.Context) ([]anomaly.Record, error) { return s.active, nil }

func (s *recordingStore) resolvedIDs() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.resolved...)
}

// history serves each target's latest stored interface poll.
type history []*observation.SNMPObservation

func (h history) LatestPerTarget(_ context.Context, kind string) ([]*observation.SNMPObservation, error) {
	if kind != sink.KindIfTable {
		return nil, nil
	}
	return h, nil
}

func storedPoll(t *testing.T, obs iftable.Observation) *observation.SNMPObservation {
	t.Helper()
	payload, err := json.Marshal(obs)
	require.NoError(t, err)
	return &observation.SNMPObservation{TargetID: obs.TargetID, Kind: sink.KindIfTable, PayloadJSON: string(payload)}
}

func (s *recordingStore) records() []anomaly.Record {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]anomaly.Record(nil), s.recs...)
}

func newProducer(t *testing.T) (*snmpanomaly.Producer, *recordingStore) {
	t.Helper()
	return restartedProducer(t, &recordingStore{}, nil)
}

// restartedProducer is a producer as the server builds it after a restart:
// the Coordinator restores store's open instances, and the producer reads
// polls as the stored history.
func restartedProducer(t *testing.T, store *recordingStore, polls history) (*snmpanomaly.Producer, *recordingStore) {
	t.Helper()
	cat, err := anomaly.NewCatalog(snmpanomaly.Defs()...)
	require.NoError(t, err)
	coord := anomaly.NewCoordinator(anomaly.NewEngine(cat), store)
	_, err = coord.Load(context.Background())
	require.NoError(t, err)
	p, err := snmpanomaly.New(coord, polls, nil)
	require.NoError(t, err)
	return p, store
}

func startProducer(t *testing.T, p *snmpanomaly.Producer) {
	t.Helper()
	require.NoError(t, p.Start(context.Background()))
	t.Cleanup(func() { require.NoError(t, p.Stop(context.Background())) })
}

func stpObs(n uint32) stp.Observation {
	return stp.Observation{TargetID: "t1", ObservedAt: time.Now(), TopologyChanges: n}
}

// A licence below Pro never starts the producer, so what the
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

func downRecords(recs []anomaly.Record) []anomaly.Record {
	var out []anomaly.Record
	for _, r := range recs {
		if r.Anomaly.DefKey == snmpanomaly.DefInterfaceDown {
			out = append(out, r)
		}
	}
	return out
}

// D-SEED-171: a port seen up before a restart and down after it still
// raises, from the poll the server stored before it stopped.
func TestARestartBetweenUpAndDownStillAlerts(t *testing.T) {
	t.Parallel()
	p, store := restartedProducer(t, &recordingStore{},
		history{storedPoll(t, port(adminUp, operUp, ""))})
	startProducer(t, p)

	p.ObserveIfTable(context.Background(), port(adminUp, operDown, ""), nil)
	require.Len(t, downRecords(store.records()), 1)
}

// Up, down, restart, down: the latest stored poll reads the port down, so
// only the instance restored from before the restart says it was up. Without
// it the producer would stop raising and Prune would resolve a port still
// down.
func TestAPortStillDownAcrossARestartKeepsRaising(t *testing.T) {
	t.Parallel()
	firstSeen := time.Now().Add(-time.Hour).UTC()
	open := anomaly.Record{Source: anomaly.SourceSNMP, Anomaly: anomaly.Anomaly{
		DefKey:    snmpanomaly.DefInterfaceDown,
		Subject:   anomaly.SubjectRef{Kind: anomaly.SubjectInterface, ID: target + "/Gi0/3"},
		Severity:  anomaly.SeverityWarning,
		FirstSeen: firstSeen, LastSeen: firstSeen, Count: 1,
	}}
	p, store := restartedProducer(t, &recordingStore{active: []anomaly.Record{open}},
		history{storedPoll(t, port(adminUp, operDown, ""))})
	startProducer(t, p)

	obs := port(adminUp, operDown, "")
	obs.ObservedAt = time.Now().UTC()
	p.ObserveIfTable(context.Background(), obs, nil)
	require.NoError(t, p.Stop(context.Background()))
	recs := downRecords(store.records())
	require.NotEmpty(t, recs, "the restored instance was not raised again")
	require.True(t, recs[len(recs)-1].Anomaly.LastSeen.Equal(obs.ObservedAt))
}

func TestAPortBackUpResolvesAtOnce(t *testing.T) {
	t.Parallel()
	p, store := newProducer(t)
	startProducer(t, p)
	ctx := context.Background()

	p.ObserveIfTable(ctx, port(adminUp, operUp, ""), nil)
	p.ObserveIfTable(ctx, port(adminUp, operDown, ""), nil)
	recs := downRecords(store.records())
	require.Len(t, recs, 1)
	require.Empty(t, store.resolvedIDs())

	p.ObserveIfTable(ctx, port(adminUp, operUp, ""), nil)
	require.Equal(t, []string{recs[0].ID}, store.resolvedIDs())
}
