package discoveryanomaly_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/anomaly"
	"github.com/MustardSeedNetworks/seed/internal/discovery"
	discoveryanomaly "github.com/MustardSeedNetworks/seed/internal/discovery/anomaly"
)

const rogueMAC = "02:00:00:00:00:0A"

// classStore keeps classes in memory; failWrite makes the next Set fail.
type classStore struct {
	classes   map[string]discovery.DeviceAuthorization
	failWrite bool
}

func (s *classStore) List(context.Context) ([]discovery.DeviceAuthorization, error) {
	out := make([]discovery.DeviceAuthorization, 0, len(s.classes))
	for _, a := range s.classes {
		out = append(out, a)
	}
	return out, nil
}

func (s *classStore) Set(
	_ context.Context, a discovery.DeviceAuthorization,
) (discovery.AuthorizationClass, error) {
	if s.failWrite {
		return "", errors.New("disk full")
	}
	before := discovery.AuthorizationUnknown
	if old, ok := s.classes[a.MAC]; ok {
		before = old.Class
	}
	if a.Class == discovery.AuthorizationUnknown {
		delete(s.classes, a.MAC)
	} else {
		s.classes[a.MAC] = a
	}
	return before, nil
}

// site is a network of discovered devices with the authorization service over
// it. A second newSite on the same platform and store is a restart.
type site struct {
	*platform

	auths   *discoveryanomaly.Authorizations
	devices []*discovery.DiscoveredDevice
}

func newSite(t *testing.T, p *platform, store *classStore) *site {
	t.Helper()
	cat, err := anomaly.NewCatalog(discoveryanomaly.Defs()...)
	require.NoError(t, err)
	p.restored = nil
	for _, rec := range p.active {
		p.restored = append(p.restored, rec)
	}
	coord := anomaly.NewCoordinator(anomaly.NewEngine(cat), p)
	_, err = coord.Load(t.Context())
	require.NoError(t, err)
	coord.SetAlertSink(p)
	s := &site{platform: p}
	s.auths, err = discoveryanomaly.NewAuthorizations(coord, store, func(mac string) *discovery.DiscoveredDevice {
		for _, d := range s.devices {
			if d.MAC == mac {
				return d
			}
		}
		return nil
	}, nil)
	require.NoError(t, err)
	return s
}

func (s *site) hear(at time.Time) {
	s.devices = []*discovery.DiscoveredDevice{
		{MAC: rogueMAC, IP: "10.0.0.10", Hostname: "printer", Vendor: "Acme", LastSeen: at},
		{MAC: "02:00:00:00:00:0B", IP: "10.0.0.11", LastSeen: at},
		{IP: "10.0.0.12", LastSeen: at}, // answered ping only
	}
}

func authorizationID(def string) string {
	return anomaly.RecordID(def, anomaly.SubjectRef{Kind: anomaly.SubjectDevice, ID: rogueMAC})
}

func (s *site) open() []string {
	ids := make([]string, 0, len(s.active))
	for id := range s.active {
		ids = append(ids, id)
	}
	return ids
}

func TestEachClassRaisesOnlyWhatItShould(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	for class, want := range map[discovery.AuthorizationClass][]string{
		"":                                  nil, // never classed
		discovery.AuthorizationUnknown:      nil,
		discovery.AuthorizationAuthorized:   nil,
		discovery.AuthorizationNeighbor:     nil,
		discovery.AuthorizationFlagged:      {authorizationID(discoveryanomaly.DefFlaggedDevice)},
		discovery.AuthorizationUnauthorized: {authorizationID(discoveryanomaly.DefUnauthorizedDevice)},
	} {
		t.Run(string(class), func(t *testing.T) {
			t.Parallel()
			s := newSite(t, &platform{active: map[string]anomaly.Record{}},
				&classStore{classes: map[string]discovery.DeviceAuthorization{}})
			if class != "" {
				_, _, err := s.auths.Set(t.Context(), rogueMAC, class, "alice", now)
				require.NoError(t, err)
			}
			require.Empty(t, s.open(), "a device discovery has not heard raises nothing")

			s.hear(now)
			require.NoError(t, s.auths.Sweep(t.Context(), s.devices, now))
			require.NoError(t, s.auths.Sweep(t.Context(), s.devices, now))
			require.ElementsMatch(t, want, s.open())
			require.Equal(t, want, s.raised)
		})
	}
}

func TestAClassChangeAppliesAtOnce(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	s := newSite(t, &platform{active: map[string]anomaly.Record{}},
		&classStore{classes: map[string]discovery.DeviceAuthorization{}})
	s.hear(now)
	set := func(class, before discovery.AuthorizationClass, open ...string) {
		t.Helper()
		// As a switch prints it: discovery's own form is what is stored.
		rec, old, err := s.auths.Set(t.Context(), "0200.0000.000a", class, "alice", now)
		require.NoError(t, err)
		require.Equal(t, rogueMAC, rec.MAC)
		require.Equal(t, before, old)
		require.ElementsMatch(t, open, s.open())
	}
	unauthorized := authorizationID(discoveryanomaly.DefUnauthorizedDevice)
	set(discovery.AuthorizationUnauthorized, discovery.AuthorizationUnknown, unauthorized)
	evidence := s.active[unauthorized].Anomaly.Evidence
	require.Equal(t, "Discovery heard printer (02:00:00:00:00:0A, 10.0.0.10, Acme), which alice classed unauthorized.",
		evidence[anomaly.EvidenceFinding])
	require.Equal(t, rogueMAC, evidence[anomaly.EvidenceTarget])
	set(discovery.AuthorizationFlagged, discovery.AuthorizationUnauthorized,
		authorizationID(discoveryanomaly.DefFlaggedDevice))
	set(discovery.AuthorizationNeighbor, discovery.AuthorizationFlagged)
	set(discovery.AuthorizationUnauthorized, discovery.AuthorizationNeighbor, unauthorized)
	set(discovery.AuthorizationUnknown, discovery.AuthorizationUnauthorized)
}

func TestAnUnauthorizedDeviceClearsAfterADayUnheard(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	p := &platform{active: map[string]anomaly.Record{}}
	store := &classStore{classes: map[string]discovery.DeviceAuthorization{}}
	s := newSite(t, p, store)
	s.hear(start)
	_, _, err := s.auths.Set(t.Context(), rogueMAC, discovery.AuthorizationUnauthorized, "alice", start)
	require.NoError(t, err)
	last := start.Add(10 * time.Hour)
	s.hear(last)
	require.NoError(t, s.auths.Sweep(t.Context(), s.devices, last))
	id := authorizationID(discoveryanomaly.DefUnauthorizedDevice)

	// After a restart discovery holds nothing until it hears it again.
	s = newSite(t, p, store)
	require.NoError(t, s.auths.Sweep(t.Context(), nil, last.Add(23*time.Hour)))
	require.Equal(t, []string{id}, s.open(), "cleared before the device had been gone a day")
	require.NoError(t, s.auths.Sweep(t.Context(), nil, last.Add(24*time.Hour)))
	require.Empty(t, s.open())
	require.Equal(t, []string{id}, s.raised, "a restart raised a second alert")
	require.Equal(t, []string{id}, s.resolved)

	// Its class waits for it, however long it is gone.
	back := last.AddDate(2, 0, 0)
	s.hear(back)
	require.NoError(t, s.auths.Sweep(t.Context(), s.devices, back))
	require.Equal(t, []string{id}, s.open())
	require.Equal(t, []string{id, id}, s.raised)
}

func TestSetRefusesWhatItCannotStore(t *testing.T) {
	t.Parallel()
	now := time.Now()
	store := &classStore{classes: map[string]discovery.DeviceAuthorization{}}
	s := newSite(t, &platform{active: map[string]anomaly.Record{}}, store)
	s.hear(now)
	_, _, err := s.auths.Set(t.Context(), rogueMAC, "trusted", "alice", now)
	require.ErrorIs(t, err, discoveryanomaly.ErrInvalidClass)
	for _, mac := range []string{"10.0.0.10", "02:00:00:00:00:00:00:0A"} {
		_, _, err = s.auths.Set(t.Context(), mac, discovery.AuthorizationFlagged, "alice", now)
		require.ErrorIs(t, err, discoveryanomaly.ErrInvalidMAC)
	}
	store.failWrite = true
	_, _, err = s.auths.Set(t.Context(), rogueMAC, discovery.AuthorizationUnauthorized, "alice", now)
	require.Error(t, err)
	require.Empty(t, s.open(), "a class that was not stored raised an anomaly")
}
