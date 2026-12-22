package discoveryanomaly_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/anomaly"
	"github.com/MustardSeedNetworks/seed/internal/discovery"
	discoveryanomaly "github.com/MustardSeedNetworks/seed/internal/discovery/anomaly"
)

// platform is the shared engine as the producer sees it: a store that keeps
// what it is given and an alert sink that counts what it is told.
type platform struct {
	mu       sync.Mutex
	active   map[string]anomaly.Record
	restored []anomaly.Record
	raised   []string
	resolved []string
}

func (p *platform) Upsert(_ context.Context, recs []anomaly.Record) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, r := range recs {
		p.active[r.ID] = r
	}
	return nil
}

func (p *platform) MarkResolved(_ context.Context, ids []string, _ time.Time) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, id := range ids {
		delete(p.active, id)
	}
	return nil
}

func (p *platform) LoadActive(context.Context) ([]anomaly.Record, error) { return p.restored, nil }

func (p *platform) Raise(_ context.Context, _ anomaly.Def, rec anomaly.Record) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.raised = append(p.raised, rec.ID)
	return nil
}

func (*platform) Escalate(context.Context, anomaly.Def, anomaly.Record) error { return nil }

func (p *platform) Resolve(_ context.Context, ids []string, _ time.Time) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.resolved = append(p.resolved, ids...)
	return nil
}

func conflict(ip string) *discovery.NetworkProblem {
	now := time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)
	return &discovery.NetworkProblem{
		Category:     discovery.ProblemCategoryIPConflict,
		Type:         "duplicate_ip",
		IPAddress:    ip,
		AffectedMACs: "02:00:00:00:00:01,02:00:00:00:00:02",
		FirstSeen:    now,
		LastSeen:     now,
		ResolvedAt:   &now,
	}
}

func TestProducerBridgesDuplicateIPProblems(t *testing.T) {
	t.Parallel()
	const ip = "10.0.0.5"
	id := anomaly.RecordID(discoveryanomaly.DefDuplicateIP, anomaly.SubjectRef{Kind: anomaly.SubjectAddress, ID: ip})
	dup := conflict(ip)
	tests := []struct {
		name     string
		restored bool
		events   func(l discovery.ProblemListener)
		active   []string
		raised   []string
		resolved []string
	}{
		{
			name:   "a conflict opens one anomaly and raises one alert",
			events: func(l discovery.ProblemListener) { l.OnProblemDetected(dup); l.OnProblemDetected(dup) },
			active: []string{id},
			raised: []string{id},
		},
		{
			name: "a cleared conflict resolves the anomaly and its alert",
			events: func(l discovery.ProblemListener) {
				l.OnProblemDetected(dup)
				l.OnProblemResolved(dup)
			},
			raised:   []string{id},
			resolved: []string{id},
		},
		{
			name: "other problems are not conflicts",
			events: func(l discovery.ProblemListener) {
				other := *dup
				other.Category = discovery.ProblemCategoryInterfaceErrors
				l.OnProblemDetected(&other)
				l.OnProblemResolved(&other)
			},
		},
		{
			name:     "a conflict still open after a restart raises no second alert",
			restored: true,
			events:   func(l discovery.ProblemListener) { l.OnProblemDetected(dup) },
			active:   []string{id},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			p := &platform{active: map[string]anomaly.Record{}}
			if tt.restored {
				p.restored = []anomaly.Record{{
					ID: id, Source: anomaly.SourceWired,
					Anomaly: anomaly.Anomaly{
						DefKey:   discoveryanomaly.DefDuplicateIP,
						Severity: anomaly.SeverityCritical,
						Subject:  anomaly.SubjectRef{Kind: anomaly.SubjectAddress, ID: ip},
						Count:    1,
						Evidence: map[string]string{
							anomaly.EvidenceFinding:       "10.0.0.5 is answered by 2 hardware addresses.",
							anomaly.EvidenceTarget:        ip,
							discoveryanomaly.EvidenceMACs: "02:00:00:00:00:01,02:00:00:00:00:02",
						},
					},
				}}
				p.active[id] = p.restored[0]
			}
			cat, err := anomaly.NewCatalog(discoveryanomaly.Defs()...)
			require.NoError(t, err)
			coord := anomaly.NewCoordinator(anomaly.NewEngine(cat), p)
			_, err = coord.Load(t.Context())
			require.NoError(t, err)
			coord.SetAlertSink(p)
			producer, err := discoveryanomaly.New(coord, nil)
			require.NoError(t, err)

			tt.events(producer)

			var active []string
			for got, rec := range p.active {
				active = append(active, got)
				require.Equal(t, anomaly.SourceWired, rec.Source)
				require.Equal(
					t,
					"02:00:00:00:00:01,02:00:00:00:00:02",
					rec.Anomaly.Evidence[discoveryanomaly.EvidenceMACs],
				)
				require.Equal(t, ip, rec.Anomaly.Evidence[anomaly.EvidenceTarget])
				require.Contains(t, rec.Anomaly.Evidence[anomaly.EvidenceFinding], "answered by 2 hardware addresses")
			}
			require.ElementsMatch(t, tt.active, active)
			require.Equal(t, tt.raised, p.raised)
			require.Equal(t, tt.resolved, p.resolved)
		})
	}
}

func TestNewRejectsNilCoordinator(t *testing.T) {
	t.Parallel()
	_, err := discoveryanomaly.New(nil, nil)
	require.Error(t, err)
}

func newProducer(t *testing.T) (*platform, *discoveryanomaly.Producer) {
	t.Helper()
	p := &platform{active: map[string]anomaly.Record{}}
	cat, err := anomaly.NewCatalog(discoveryanomaly.Defs()...)
	require.NoError(t, err)
	coord := anomaly.NewCoordinator(anomaly.NewEngine(cat), p)
	_, err = coord.Load(t.Context())
	require.NoError(t, err)
	coord.SetAlertSink(p)
	producer, err := discoveryanomaly.New(coord, nil)
	require.NoError(t, err)
	return p, producer
}

// maskedAddress is the address the bad-mask cases flag.
const maskedAddress = "10.0.0.5"

func badMask() *discovery.NetworkProblem {
	const ip = maskedAddress
	now := time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)
	return &discovery.NetworkProblem{
		Category:       discovery.ProblemCategoryAddressing,
		Type:           discovery.ProblemTypeBadMask,
		IPAddress:      ip,
		DeviceID:       "02:00:00:00:00:05",
		Description:    ip + " on sw1 has mask /16 (255.255.0.0); the gateway 10.0.0.1 uses /24 (255.255.255.0) on the same network.",
		CurrentValue:   16,
		ThresholdValue: 24,
		Metadata: map[string]any{
			discovery.MetadataReferenceSource: "the gateway 10.0.0.1",
			discovery.MetadataDeviceName:      "sw1",
		},
		FirstSeen:  now,
		LastSeen:   now,
		ResolvedAt: &now,
	}
}

func TestProducerRaisesABadMask(t *testing.T) {
	t.Parallel()
	const ip = maskedAddress
	p, producer := newProducer(t)
	producer.OnProblemDetected(badMask())

	id := anomaly.RecordID(discoveryanomaly.DefBadMask, anomaly.SubjectRef{Kind: anomaly.SubjectAddress, ID: ip})
	rec, ok := p.active[id]
	require.True(t, ok, "active: %v", p.active)
	require.Equal(t, anomaly.SourceWired, rec.Source)
	require.Equal(t, map[string]string{
		anomaly.EvidenceFinding:                  badMask().Description,
		anomaly.EvidenceTarget:                   ip,
		anomaly.EvidenceDevice:                   "sw1",
		discoveryanomaly.EvidenceReferenceSource: "the gateway 10.0.0.1",
		"value":                                  "16",
		"threshold":                              "24",
	}, rec.Anomaly.Evidence)
	require.Equal(t, []string{id}, p.raised)
}

// An address both duplicated and badly masked carries two anomalies, and the
// mask clearing resolves only its own.
func TestProducerResolvesOnlyTheProblemThatCleared(t *testing.T) {
	t.Parallel()
	const ip = maskedAddress
	p, producer := newProducer(t)
	producer.OnProblemDetected(conflict(ip))
	producer.OnProblemDetected(badMask())
	producer.OnProblemResolved(badMask())

	subject := anomaly.SubjectRef{Kind: anomaly.SubjectAddress, ID: ip}
	require.Equal(t, []string{anomaly.RecordID(discoveryanomaly.DefBadMask, subject)}, p.resolved)
	_, open := p.active[anomaly.RecordID(discoveryanomaly.DefDuplicateIP, subject)]
	require.True(t, open, "the duplicate IP anomaly was resolved with the mask")
}

func TestProducerRaisesAnSNMPv3DeviceAnsweringACommunity(t *testing.T) {
	t.Parallel()
	const ip = "10.0.0.1"
	now := time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)
	problem := &discovery.NetworkProblem{
		Category: discovery.ProblemCategorySecurity, Type: discovery.ProblemTypeSNMPCommunity,
		IPAddress: ip, DeviceID: "02:00:00:00:00:01",
		Description: ip + " (core) answered SNMPv3, and also answered an SNMPv2c request made with a " +
			"configured community string, which crosses the network in cleartext.",
		Metadata:  map[string]any{discovery.MetadataDeviceName: "core"},
		FirstSeen: now, LastSeen: now, ResolvedAt: &now,
	}
	p, producer := newProducer(t)
	producer.OnProblemDetected(problem)

	id := anomaly.RecordID(
		discoveryanomaly.DefSNMPv3AnswersV2c,
		anomaly.SubjectRef{Kind: anomaly.SubjectDevice, ID: ip},
	)
	rec, ok := p.active[id]
	require.True(t, ok, "active: %v", p.active)
	require.Equal(t, map[string]string{
		anomaly.EvidenceFinding: problem.Description,
		anomaly.EvidenceTarget:  ip,
		anomaly.EvidenceDevice:  "core",
		"value":                 "1",
		"threshold":             "0",
	}, rec.Anomaly.Evidence)

	producer.OnProblemResolved(problem)
	require.Equal(t, []string{id}, p.resolved)
}

// A duplicate that ended while Seed was down is resolved once a probe completes
// without it; a probe that could not run resolves nothing.
func TestResolveEndedDuplicates(t *testing.T) {
	t.Parallel()
	p, producer := newProducer(t)
	producer.OnProblemDetected(conflict("10.0.0.5"))
	producer.OnProblemDetected(conflict("10.0.0.6"))
	still := map[string][]string{"10.0.0.6": {"02:00:00:00:00:01", "02:00:00:00:00:02"}}

	producer.ResolveEndedDuplicates(t.Context(), func() (map[string][]string, bool) { return nil, false })
	require.Len(t, p.active, 2)
	producer.ResolveEndedDuplicates(t.Context(), func() (map[string][]string, bool) { return still, true })
	require.Len(t, p.active, 1)
	require.Equal(t, []string{anomaly.RecordID(discoveryanomaly.DefDuplicateIP,
		anomaly.SubjectRef{Kind: anomaly.SubjectAddress, ID: "10.0.0.5"})}, p.resolved)
}

// Bad masks and answering communities that ended while Seed was down are
// resolved once their device is profiled without the problem, and not by a
// sweep that has not profiled it (#4373).
func TestResolveEndedSNMP(t *testing.T) {
	t.Parallel()
	p, producer := newProducer(t)
	producer.OnProblemDetected(badMask())
	producer.OnProblemDetected(&discovery.NetworkProblem{
		Type: discovery.ProblemTypeSNMPCommunity, IPAddress: maskedAddress, LastSeen: time.Now(),
	})
	require.Len(t, p.active, 2)
	host := &discovery.DiscoveredDevice{IP: maskedAddress}
	gw := &discovery.DiscoveredDevice{IP: "10.0.0.1", SNMPData: &discovery.SNMPFullData{
		IPAddresses: []discovery.SNMPIPAddress{{Address: "10.0.0.1", Prefix: 24}},
	}}
	sweep := func() { producer.ResolveEndedSNMP(t.Context(), []*discovery.DiscoveredDevice{gw, host}, "10.0.0.1") }

	sweep()
	require.Len(t, p.active, 2, "the sweep did not profile the device")

	host.SNMPData = &discovery.SNMPFullData{
		AnswersCommunity: true,
		IPAddresses:      []discovery.SNMPIPAddress{{Address: maskedAddress, Prefix: 24}},
	}
	sweep()
	require.Len(t, p.active, 1, "only the mask was fixed")

	host.SNMPData.AnswersCommunity = false
	sweep()
	require.Empty(t, p.active)
	require.Len(t, p.resolved, 2)
}
