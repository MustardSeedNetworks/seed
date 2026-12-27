package targets_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/polling"
	"github.com/MustardSeedNetworks/seed/internal/polling/targets"
)

type fakeRepo struct {
	store     map[string]*polling.Target
	createErr error
	failIP    string
	created   int
}

func unlimited() int { return 0 }

func newFakeRepo() *fakeRepo { return &fakeRepo{store: map[string]*polling.Target{}} }

func (f *fakeRepo) ListAll(context.Context, string) ([]*polling.Target, error) {
	out := make([]*polling.Target, 0, len(f.store))
	for _, t := range f.store {
		out = append(out, t)
	}
	return out, nil
}

func (f *fakeRepo) Get(_ context.Context, _ string, id string) (*polling.Target, error) {
	if t, ok := f.store[id]; ok {
		return t, nil
	}
	return nil, polling.ErrTargetNotFound
}

func (f *fakeRepo) Create(_ context.Context, t *polling.Target) error {
	if f.createErr != nil && (f.failIP == "" || f.failIP == t.IPAddress) {
		return f.createErr
	}
	f.created++
	if t.ID == "" {
		t.ID = fmt.Sprintf("generated-%d", f.created)
	}
	f.store[t.ID] = t
	return nil
}

func (f *fakeRepo) Update(_ context.Context, _ string, t *polling.Target) error {
	if _, ok := f.store[t.ID]; !ok {
		return polling.ErrTargetNotFound
	}
	f.store[t.ID] = t
	return nil
}

func (f *fakeRepo) Delete(_ context.Context, _ string, id string) error {
	if _, ok := f.store[id]; !ok {
		return polling.ErrTargetNotFound
	}
	delete(f.store, id)
	return nil
}

func (f *fakeRepo) SetNetwork(context.Context, string, string, string, polling.Network) (bool, error) {
	return false, nil
}

func (f *fakeRepo) ForgetNetwork(_ context.Context, _, id string) error {
	f.store[id].Found = false
	return nil
}

func here() polling.Network {
	return polling.Network{Prefix: "10.44.40.0/24", GatewayMAC: "02:00:00:00:00:A1"}
}

func TestCreateClassifiesRepoValidationError(t *testing.T) {
	repo := newFakeRepo()
	repo.createErr = errors.New("polling_targets: name must be unique")
	svc := targets.NewService(repo, unlimited)

	err := svc.Create(context.Background(), &polling.Target{Name: "x", IPAddress: "10.0.0.1"})
	var ve targets.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("want ValidationError, got %v", err)
	}
	if ve.Msg != "polling_targets: name must be unique" {
		t.Errorf("validation message not preserved: %q", ve.Msg)
	}
}

func TestCreateAndUpdateRefuseAnAddressThatCannotBePolled(t *testing.T) {
	t.Parallel()
	repo := newFakeRepo()
	s := targets.NewService(repo, unlimited)
	bad := &polling.Target{ID: "a", IPAddress: "10.0.0.1:161"}
	require.ErrorIs(t, s.Create(t.Context(), bad), targets.ErrInvalidAddress)
	_, err := s.CreateMissing(t.Context(), "c", polling.Network{}, nil, []*polling.Target{bad})
	require.ErrorIs(t, err, targets.ErrInvalidAddress)
	repo.store["a"] = &polling.Target{ID: "a", IPAddress: "10.0.0.1"}
	_, err = s.Update(t.Context(), "c", bad)
	require.ErrorIs(t, err, targets.ErrInvalidAddress)
	require.Equal(t, "10.0.0.1", repo.store["a"].IPAddress)
}

func TestGetAndDeleteMapNotFound(t *testing.T) {
	svc := targets.NewService(newFakeRepo(), unlimited)
	if _, err := svc.Get(context.Background(), "acme", "missing"); !errors.Is(err, targets.ErrNotFound) {
		t.Errorf("Get: want ErrNotFound, got %v", err)
	}
	if err := svc.Delete(context.Background(), "acme", "missing"); !errors.Is(err, targets.ErrNotFound) {
		t.Errorf("Delete: want ErrNotFound, got %v", err)
	}
}

func TestUpdateEchoesFreshRowAndMapsNotFound(t *testing.T) {
	repo := newFakeRepo()
	repo.store["t1"] = &polling.Target{ID: "t1", Name: "old"}
	svc := targets.NewService(repo, unlimited)

	got, err := svc.Update(context.Background(), "acme", &polling.Target{ID: "t1", Name: "new", IPAddress: "10.0.0.1"})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if got.Name != "new" {
		t.Errorf("Update did not echo the fresh row: %+v", got)
	}

	_, err = svc.Update(context.Background(), "acme", &polling.Target{ID: "nope", IPAddress: "10.0.0.1"})
	if !errors.Is(err, targets.ErrNotFound) {
		t.Errorf("Update missing: want ErrNotFound, got %v", err)
	}
}

func target(ip, name string) *polling.Target {
	return &polling.Target{ClientID: "acme", Name: name, IPAddress: ip, SNMPVersion: "v2c"}
}

// CreateMissing is "add what is not there": discovery promotes the devices a
// sweep found answering SNMP, and the sweep runs again every minute
// (seed#2692). An address that already has a target keeps it untouched — a
// disabled target is how an operator says "do not poll this".
func TestCreateMissingAddsOnlyAbsentAddresses(t *testing.T) {
	repo := newFakeRepo()
	svc := targets.NewService(repo, unlimited)
	existing := &polling.Target{
		ID: "tgt-1", ClientID: "acme", Name: "operator's own",
		IPAddress: "10.44.40.1", SNMPVersion: "v2c", Enabled: false,
	}
	if err := svc.Create(context.Background(), existing); err != nil {
		t.Fatalf("seed: %v", err)
	}

	promoted, err := svc.CreateMissing(context.Background(), "acme", here(), nil, []*polling.Target{
		target("10.44.40.1", "edge-rtr"),
		target("10.44.40.2", "core-sw"),
		nil,
	})
	if err != nil {
		t.Fatalf("CreateMissing: %v", err)
	}

	if len(promoted.Created) != 1 {
		t.Errorf("created = %d, want 1", len(promoted.Created))
	}
	if len(repo.store) != 2 {
		t.Fatalf("store holds %d targets, want 2: %+v", len(repo.store), repo.store)
	}
	if kept := repo.store["tgt-1"]; kept.Name != "operator's own" || kept.Enabled {
		t.Errorf("existing target was rewritten: %+v", kept)
	}
}

// Two candidates for one address are one target.
func TestCreateMissingCollapsesDuplicateAddresses(t *testing.T) {
	repo := newFakeRepo()
	svc := targets.NewService(repo, unlimited)

	promoted, err := svc.CreateMissing(context.Background(), "acme", here(), nil, []*polling.Target{
		target("10.44.40.2", "core-sw"),
		target("10.44.40.2", "core-sw again"),
	})
	if err != nil {
		t.Fatalf("CreateMissing: %v", err)
	}
	if len(promoted.Created) != 1 || len(repo.store) != 1 {
		t.Errorf("created %d targets (store %d), want 1", len(promoted.Created), len(repo.store))
	}
}

// One unusable candidate must not cost the others their targets: a sweep of a
// hundred devices should not lose ninety-nine promotions to one bad row.
func TestCreateMissingReportsFailuresAndKeepsGoing(t *testing.T) {
	repo := newFakeRepo()
	repo.createErr = errors.New("polling_targets: IPAddress required")
	repo.failIP = "10.44.40.1"
	svc := targets.NewService(repo, unlimited)

	promoted, err := svc.CreateMissing(context.Background(), "acme", here(), nil, []*polling.Target{
		target("10.44.40.1", "edge-rtr"),
		target("10.44.40.2", "core-sw"),
	})

	if err == nil {
		t.Fatal("CreateMissing returned no error although a write failed")
	}
	if len(promoted.Created) != 1 || len(repo.store) != 1 {
		t.Errorf("created %d targets (store %d), want the one that could be written",
			len(promoted.Created), len(repo.store))
	}
}

// Concurrent callers see one target per address. The read and the writes are
// one operation, or two sweeps that overlap each create a row for the same
// device.
func TestCreateMissingIsSerialised(t *testing.T) {
	repo := newFakeRepo()
	svc := targets.NewService(repo, unlimited)

	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if _, err := svc.CreateMissing(context.Background(), "acme", here(), nil, []*polling.Target{
				target("10.44.40.1", "edge-rtr"),
				target("10.44.40.2", "core-sw"),
			}); err != nil {
				t.Errorf("CreateMissing: %v", err)
			}
		})
	}
	wg.Wait()

	if len(repo.store) != 2 {
		t.Fatalf("store holds %d targets, want 2: %+v", len(repo.store), repo.store)
	}
}

// The licence caps how many targets a client holds (estate_polling, seed#2327):
// the create that would pass the cap is refused with the limit it hit, and a
// delete frees a slot. The limit is read per create, so a licence change
// applies without a restart.
func TestCreateRefusedAtLicenceLimit(t *testing.T) {
	repo := newFakeRepo()
	limit := 2
	svc := targets.NewService(repo, func() int { return limit })
	ctx := context.Background()

	for _, ip := range []string{"10.44.40.1", "10.44.40.2"} {
		if err := svc.Create(ctx, target(ip, ip)); err != nil {
			t.Fatalf("create %s under the limit: %v", ip, err)
		}
	}
	refused := svc.Create(ctx, target("10.44.40.3", "third"))
	var le targets.LimitError
	if !errors.As(refused, &le) || le.Limit != 2 {
		t.Fatalf("third create: want LimitError{2}, got %v", refused)
	}
	if len(repo.store) != 2 {
		t.Errorf("refused create was written: store holds %d", len(repo.store))
	}

	if delErr := svc.Delete(ctx, "acme", "generated-1"); delErr != nil {
		t.Fatalf("delete: %v", delErr)
	}
	if err := svc.Create(ctx, target("10.44.40.3", "third")); err != nil {
		t.Errorf("create after a delete freed a slot: %v", err)
	}

	limit = 0
	if err := svc.Create(ctx, target("10.44.40.4", "fourth")); err != nil {
		t.Errorf("create once the licence is unlimited: %v", err)
	}
}

// Discovery promotes every SNMP-answering device a sweep finds, so it is the
// path that would quietly pass the cap if only the handler checked it.
func TestCreateMissingStopsAtLicenceLimit(t *testing.T) {
	repo := newFakeRepo()
	svc := targets.NewService(repo, func() int { return 2 })
	ctx := context.Background()
	if err := svc.Create(ctx, target("10.44.40.1", "operator's own")); err != nil {
		t.Fatalf("seed: %v", err)
	}

	promoted, err := svc.CreateMissing(ctx, "acme", here(), nil, []*polling.Target{
		target("10.44.40.1", "edge-rtr"),
		target("10.44.40.2", "core-sw"),
		target("10.44.40.3", "dist-sw"),
		target("10.44.40.4", "access-sw"),
	})

	var le targets.LimitError
	if !errors.As(err, &le) || le.Limit != 2 {
		t.Fatalf("want LimitError{2}, got %v", err)
	}
	if promoted.PastLimit != 2 {
		t.Errorf("past the limit = %d, want 2", promoted.PastLimit)
	}
	if len(promoted.Created) != 1 || len(repo.store) != 2 {
		t.Errorf("created %d (store %d), want 1 created and the store at the limit",
			len(promoted.Created), len(repo.store))
	}
}

func TestCreateMissingKeepsNetworksApart(t *testing.T) {
	there := polling.Network{Prefix: "10.44.40.0/24", GatewayMAC: "02:00:00:00:00:B1"}
	otherRange := polling.Network{Prefix: "10.44.0.0/16", GatewayMAC: "02:00:00:00:00:A1"}
	for name, tc := range map[string]struct {
		existing polling.Target
		now      polling.Network
		created  int
	}{
		"found here":                      {polling.Target{Found: true, Network: here()}, here(), 0},
		"found at another site":           {polling.Target{Found: true, Network: here()}, there, 1},
		"found in another range":          {polling.Target{Found: true, Network: here()}, otherRange, 1},
		"found, and not heard since":      {polling.Target{Found: true}, here(), 1},
		"a person's own is for all sites": {polling.Target{}, there, 0},
	} {
		t.Run(name, func(t *testing.T) {
			repo := newFakeRepo()
			tc.existing.ID, tc.existing.IPAddress = "before", "10.44.40.2"
			repo.store["before"] = &tc.existing
			svc := targets.NewService(repo, unlimited)
			promoted, err := svc.CreateMissing(t.Context(), "acme", tc.now, nil,
				[]*polling.Target{target("10.44.40.2", "core-sw")})
			if err != nil {
				t.Fatal(err)
			}
			if len(promoted.Created) != tc.created {
				t.Fatalf("created %d, want %d", len(promoted.Created), tc.created)
			}
			for _, added := range promoted.Created {
				if !added.Found || added.Network != tc.now {
					t.Errorf("added as found=%v on %+v", added.Found, added.Network)
				}
			}
		})
	}
}

func TestAPersonAddsAnAddressOnce(t *testing.T) {
	repo := newFakeRepo()
	repo.store["found"] = &polling.Target{ID: "found", Name: "by scan", IPAddress: "10.44.40.2", Found: true}
	repo.store["old1"] = &polling.Target{ID: "old1", Name: "v2", IPAddress: "10.44.40.9"}
	repo.store["old2"] = &polling.Target{ID: "old2", Name: "v3", IPAddress: "10.44.40.9"}
	svc := targets.NewService(repo, unlimited)
	refused := func(err error, name string) {
		t.Helper()
		var taken targets.AddressTakenError
		if !errors.As(err, &taken) || taken.Name != name {
			t.Errorf("want AddressTakenError{%s}, got %v", name, err)
		}
	}

	own := target("10.44.40.2", "mine")
	if err := svc.Create(t.Context(), own); err != nil {
		t.Fatalf("a found one is no reason to refuse: %v", err)
	}
	refused(svc.Create(t.Context(), target("10.44.40.2", "mine again")), "mine")
	other := target("10.44.40.3", "other")
	if err := svc.Create(t.Context(), other); err != nil {
		t.Fatal(err)
	}
	_, err := svc.Update(t.Context(), "acme", &polling.Target{ID: other.ID, IPAddress: "10.44.40.2"})
	refused(err, "mine")
	if _, err = svc.Update(t.Context(), "acme",
		&polling.Target{ID: "old1", Name: "renamed", IPAddress: "10.44.40.9"}); err != nil {
		t.Errorf("two from before the check can still be edited: %v", err)
	}
}

func TestAskEverywhereMakesAFoundTargetAPersonsOwn(t *testing.T) {
	repo := newFakeRepo()
	repo.store["found"] = &polling.Target{ID: "found", Name: "by scan", IPAddress: "10.44.40.2", Found: true}
	repo.store["found too"] = &polling.Target{ID: "found too", Name: "other site", IPAddress: "10.44.40.2", Found: true}
	svc := targets.NewService(repo, func() int { return 2 })
	if target, err := svc.AskEverywhere(t.Context(), "acme", "found"); err != nil || target.Found {
		t.Fatalf("at the licence limit too, as it adds none: %v, %v", target, err)
	}
	var taken targets.AddressTakenError
	if _, err := svc.AskEverywhere(t.Context(), "acme", "found too"); !errors.As(err, &taken) {
		t.Errorf("want AddressTakenError, got %v", err)
	}
	if _, err := svc.AskEverywhere(t.Context(), "acme", "missing"); !errors.Is(err, targets.ErrNotFound) {
		t.Errorf("want ErrNotFound, got %v", err)
	}
}
