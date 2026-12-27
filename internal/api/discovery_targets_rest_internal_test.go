package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/app"
	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/discovery"
	"github.com/MustardSeedNetworks/seed/internal/license"
	"github.com/MustardSeedNetworks/seed/internal/polling"
	snmppoller "github.com/MustardSeedNetworks/seed/internal/polling/snmp"
	"github.com/MustardSeedNetworks/seed/internal/protocols/snmp"
	"github.com/MustardSeedNetworks/seed/internal/scheduler"
)

// siteA and siteB have the same addresses.
func siteA() discovery.DeviceNetwork {
	return discovery.DeviceNetwork{Prefix: "192.0.2.0/24", GatewayMAC: "02:00:00:00:00:A1"}
}

func siteB() discovery.DeviceNetwork {
	return discovery.DeviceNetwork{Prefix: "192.0.2.0/24", GatewayMAC: "02:00:00:00:00:B1"}
}

// place is where the computer is in a test.
type place struct {
	mu     sync.Mutex
	here   discovery.DeviceNetwork
	swept  bool
	absent string // an address whose device was not heard here
}

func at(here discovery.DeviceNetwork) *place { return &place{here: here, swept: true} }

func (p *place) Here() discovery.DeviceNetwork {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.here
}

func (p *place) SweptHere() discovery.DeviceNetwork {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.swept {
		return discovery.DeviceNetwork{}
	}
	return p.here
}

func (p *place) HasAddress(device *discovery.DiscoveredDevice) bool { return device.IP != p.absent }

func (p *place) moveTo(here discovery.DeviceNetwork, swept bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.here, p.swept = here, swept
}

// recordingScheduler has the jobs of the targets that are enabled.
type recordingScheduler struct {
	noopScheduler

	jobs map[string]scheduler.Job
}

func (r *recordingScheduler) Register(job scheduler.Job) { r.jobs[job.ID()] = job }

func (r *recordingScheduler) Unregister(id string) bool {
	delete(r.jobs, id)
	return true
}

// recordingStore notes who is polled, and can fail to be read.
type recordingStore struct {
	*database.PollingTargetRepository

	down   bool
	polled map[string]bool
}

func (r *recordingStore) ListEnabled(ctx context.Context) ([]*polling.Target, error) {
	if r.down {
		return nil, errors.New("the database is locked")
	}
	return r.PollingTargetRepository.ListEnabled(ctx)
}

func (r *recordingStore) UpdateLastPoll(_ context.Context, _, id, _, _ string) error {
	r.polled[id] = true
	return nil
}

type polledTargets struct {
	*Server

	db    *database.DB
	where *place
	sched *recordingScheduler
	store *recordingStore
}

func newPolledTargets(t *testing.T) *polledTargets {
	t.Helper()
	s, db := newPromotionTestServer(t)
	seedCredential(t, db, "cred-v2c", polling.CredentialKindV2c)
	p := &polledTargets{
		Server: s,
		db:     db,
		where:  at(siteA()),
		store:  &recordingStore{polled: map[string]bool{}, PollingTargetRepository: db.PollingTargets()},
	}
	s.where = p.where
	p.start(t)
	return p
}

// start is a start of Seed.
func (p *polledTargets) start(t *testing.T) {
	t.Helper()
	p.sched = &recordingScheduler{jobs: map[string]scheduler.Job{}}
	p.snmpPoller = snmppoller.NewPoller(p.store, p.sched, nil)
	p.snmpPoller.SetRests(p.targetRests)
	require.NoError(t, p.snmpPoller.Start(t.Context()))
	t.Cleanup(func() { _ = p.snmpPoller.Stop(context.Background()) })
}

func (p *polledTargets) moveTo(t *testing.T, here discovery.DeviceNetwork) {
	t.Helper()
	p.where.moveTo(here, false)
}

func (p *polledTargets) sweep(t *testing.T, devices ...*discovery.DiscoveredDevice) {
	t.Helper()
	p.where.moveTo(p.where.Here(), true)
	p.promoteDiscoveredDevices(t.Context(), devices)
}

// polls has the ids of the targets that are polled when they are due.
func (p *polledTargets) polls(t *testing.T) map[string]bool {
	t.Helper()
	p.store.polled = map[string]bool{}
	for _, job := range p.sched.jobs {
		require.NoError(t, job.Run(t.Context()))
	}
	return p.store.polled
}

// rests is why each target rests, by its name; and checks that the poller agrees.
func (p *polledTargets) rests(t *testing.T) map[string]polling.Rest {
	t.Helper()
	rests, polled := map[string]polling.Rest{}, p.polls(t)
	for _, target := range listTargets(t, p.Server) {
		rests[target.Name] = p.targetRest(target)
		require.Equal(t, rests[target.Name] == polling.RestNone, polled[target.ID], target.Name)
	}
	return rests
}

func (p *polledTargets) byHand(t *testing.T, address string) *polling.Target {
	t.Helper()
	target := &polling.Target{
		ClientID: database.DefaultClientID, Name: "mine", IPAddress: address, CredentialsID: "cred-v2c", Enabled: true,
	}
	require.NoError(t, p.pollingTargets.Create(t.Context(), target))
	p.reloadSNMPPoller(t.Context())
	return target
}

func sw(address, name string) *discovery.DiscoveredDevice {
	return answered(address, name, "cred-v2c", snmp.VersionV2c)
}

func TestAFoundTargetIsPolledOnItsNetworkOnly(t *testing.T) {
	p := newPolledTargets(t)
	p.byHand(t, "198.51.100.7")
	p.sweep(t, sw("192.0.2.9", "switch A"), sw("198.51.100.9", "routed A"))
	awake := map[string]polling.Rest{"mine": "", "switch A": "", "routed A": ""}
	require.Equal(t, awake, p.rests(t))

	p.moveTo(t, discovery.DeviceNetwork{})
	require.Equal(t, map[string]polling.Rest{
		"mine": "", "switch A": polling.RestUndecided, "routed A": polling.RestUndecided,
	}, p.rests(t))

	p.moveTo(t, siteB())
	away := map[string]polling.Rest{
		"mine": "", "switch A": polling.RestElsewhere, "routed A": polling.RestElsewhere,
	}
	require.Equal(t, away, p.rests(t))
	p.sweep(t, sw("192.0.2.9", "switch B"))
	away["switch B"] = ""
	require.Equal(t, away, p.rests(t), "the same address at another site is another target")

	p.moveTo(t, siteA())
	awake["switch B"] = polling.RestElsewhere
	require.Equal(t, awake, p.rests(t))
	p.sweep(t, sw("192.0.2.9", "switch A"))
	require.Equal(t, awake, p.rests(t))

	p.moveTo(t, discovery.DeviceNetwork{Prefix: "192.0.2.0/24"})
	require.Equal(t, map[string]polling.Rest{
		"mine": "", "switch A": polling.RestRouter, "routed A": polling.RestRouter, "switch B": polling.RestRouter,
	}, p.rests(t), "many sites have this range")
	p.moveTo(t, discovery.DeviceNetwork{Prefix: "192.0.2.0/24", GatewayMAC: discovery.NoGateway})
	require.Equal(t, polling.RestElsewhere, p.rests(t)["switch A"])
	p.sweep(t, sw("192.0.2.10", "no router"))
	require.Equal(t, polling.RestNone, p.rests(t)["no router"])
	p.moveTo(t, discovery.DeviceNetwork{Prefix: "192.0.2.0/25"})
	require.Equal(t, polling.RestElsewhere, p.rests(t)["switch A"])
}

func TestAFoundTargetWaitsForTheNetworkAtTheStart(t *testing.T) {
	p := newPolledTargets(t)
	p.byHand(t, "198.51.100.7")
	p.sweep(t, sw("192.0.2.9", "switch"))
	require.NoError(t, p.snmpPoller.Stop(t.Context()))
	p.where.moveTo(discovery.DeviceNetwork{}, false)
	p.start(t)
	require.Equal(t, map[string]polling.Rest{"mine": "", "switch": polling.RestUndecided}, p.rests(t))
	p.moveTo(t, siteA())
	require.Equal(t, map[string]polling.Rest{"mine": "", "switch": ""}, p.rests(t))
}

func TestLeavingANetworkEndsThePollsWithoutTheDatabase(t *testing.T) {
	p := newPolledTargets(t)
	p.sweep(t, sw("192.0.2.9", "switch"))
	require.Len(t, p.polls(t), 1)
	p.store.down = true
	p.moveTo(t, siteB())
	require.Empty(t, p.polls(t))
	p.moveTo(t, siteA())
	require.Len(t, p.polls(t), 1)
}

// The router may be replaced. The devices stay the same.
func TestATargetFollowsItsDeviceToANewRouter(t *testing.T) {
	const mac = "02:00:00:00:00:C1"
	switchWith := func(mac string) *discovery.DiscoveredDevice {
		device := sw("192.0.2.9", "switch")
		device.MAC = mac
		return device
	}
	p := newPolledTargets(t)
	p.sweep(t, switchWith(mac), sw("198.51.100.9", "routed"))
	p.moveTo(t, siteB())
	require.Equal(t, map[string]polling.Rest{
		"switch": polling.RestElsewhere, "routed": polling.RestElsewhere,
	}, p.rests(t), "until a scan has heard it")
	id := listTargets(t, p.Server)[1].ID
	p.sweep(t, switchWith(mac))
	require.Equal(t, map[string]polling.Rest{"switch": "", "routed": polling.RestElsewhere}, p.rests(t))
	require.Equal(t, id, listTargets(t, p.Server)[1].ID, "the same target")

	p.moveTo(t, siteA())
	p.sweep(t, switchWith("02:00:00:00:00:C2"))
	require.Len(t, listTargets(t, p.Server), 3, "another device at the address has a target of its own")
	p.moveTo(t, discovery.DeviceNetwork{Prefix: "192.0.2.0/25", GatewayMAC: siteA().GatewayMAC})
	p.sweep(t, switchWith(mac))
	require.Len(t, listTargets(t, p.Server), 4, "nor does a target follow into another range")
}

func TestARestingTargetIsNotAskedByHand(t *testing.T) {
	p := newPolledTargets(t)
	p.sweep(t, sw("192.0.2.9", "switch"))
	found := listTargets(t, p.Server)[0]
	require.Equal(t, http.StatusOK, postPoll(t, p.Server, found.ID).Code)
	p.moveTo(t, siteB())
	p.store.polled = map[string]bool{}
	rec := postPoll(t, p.Server, found.ID)
	require.Equal(t, http.StatusConflict, rec.Code)
	require.Contains(t, rec.Body.String(), "found on another network")
	require.Empty(t, p.store.polled)
	require.ErrorIs(t, p.snmpPoller.PollNow(t.Context(), found), snmppoller.ErrResting)

	mine := p.byHand(t, "192.0.2.9")
	require.Equal(t, http.StatusOK, postPoll(t, p.Server, mine.ID).Code)
	rec = postPoll(t, p.Server, found.ID)
	require.Contains(t, rec.Body.String(), "added a target for this address yourself")
}

func TestNoReasonLetsARestingTargetBeAskedByHand(t *testing.T) {
	nowhere, noRouter := discovery.DeviceNetwork{}, discovery.DeviceNetwork{Prefix: siteA().Prefix}
	for rest, tc := range map[polling.Rest]struct {
		network   discovery.DeviceNetwork // of the target
		here      discovery.DeviceNetwork
		mac       string // of the device that Seed knows at the address
		ownAsWell bool
	}{
		polling.RestSuperseded: {network: siteA(), here: siteA(), ownAsWell: true},
		polling.RestUnheard:    {here: siteA(), mac: "02:00:00:00:00:C1"},
		polling.RestUnmatched:  {here: siteA()},
		polling.RestUndecided:  {network: siteA(), here: nowhere},
		polling.RestRouter:     {network: siteA(), here: noRouter},
		polling.RestElsewhere:  {network: siteA(), here: siteB()},
	} {
		t.Run(string(rest), func(t *testing.T) {
			p := newPolledTargets(t)
			require.NoError(
				t,
				p.db.Devices().Create(t.Context(), &database.Device{IPAddress: "192.0.2.9", MACAddress: tc.mac}),
			)
			target := &polling.Target{
				ClientID: database.DefaultClientID, Name: "found", IPAddress: "192.0.2.9", Enabled: true,
				Found: true, Network: polling.Network(tc.network),
			}
			require.NoError(t, p.db.PollingTargets().Create(t.Context(), target))
			require.NoError(t, p.db.PollingTargets().UpdateLastPoll(t.Context(), target.ClientID, target.ID, "ok", ""))
			if tc.ownAsWell {
				p.byHand(t, "192.0.2.9")
			}
			p.where.moveTo(tc.here, false)

			rec := postPoll(t, p.Server, target.ID)
			require.Equal(t, http.StatusConflict, rec.Code)
			require.Contains(t, rec.Body.String(), restReason(rest))
			after, err := p.pollingTargets.Get(t.Context(), target.ClientID, target.ID)
			require.NoError(t, err)
			require.Equal(t, rest, p.targetRest(after))
			require.ErrorIs(t, p.snmpPoller.PollNow(t.Context(), after), snmppoller.ErrResting)
			require.Empty(t, p.store.polled, "last_status stays as it was")
			require.Equal(t, "ok", after.LastStatus)
		})
	}
}

func TestTheLogTellsHowManyTargetsWait(t *testing.T) {
	p := newPolledTargets(t)
	p.sweep(t, sw("192.0.2.1", "has a network"))
	p.byHand(t, "192.0.2.2")
	var log strings.Builder
	logger := slog.New(slog.NewTextHandler(&log, nil))
	logWaiting(t.Context(), logger, p.store)
	require.Empty(t, log.String())

	require.NoError(t, p.db.Devices().Create(t.Context(),
		&database.Device{IPAddress: "192.0.2.3", MACAddress: "02:00:00:00:00:C1"}))
	for _, address := range []string{"192.0.2.3", "198.51.100.4"} {
		require.NoError(t, p.db.PollingTargets().Create(t.Context(), &polling.Target{
			ClientID: database.DefaultClientID, Name: address, IPAddress: address, Found: true, Enabled: true,
		}))
	}
	logWaiting(t.Context(), logger, p.store)
	require.Contains(t, log.String(), "targets=2 without_mac=1")
}

func TestAPersonsTargetReplacesTheFoundOnes(t *testing.T) {
	p := newPolledTargets(t)
	p.sweep(t, sw("192.0.2.9", "switch"))
	mine := p.byHand(t, "192.0.2.9")
	require.Equal(t, map[string]polling.Rest{"mine": "", "switch": polling.RestSuperseded}, p.rests(t))
	require.NoError(t, p.pollingTargets.Delete(t.Context(), database.DefaultClientID, mine.ID))
	p.reloadSNMPPoller(t.Context())
	require.Equal(t, map[string]polling.Rest{"switch": ""}, p.rests(t))

	found := listTargets(t, p.Server)[0]
	found.Name = "renamed"
	_, err := p.pollingTargets.Update(t.Context(), database.DefaultClientID, found)
	require.NoError(t, err)
	p.moveTo(t, siteB())
	require.Equal(t, map[string]polling.Rest{"renamed": polling.RestElsewhere}, p.rests(t))
	found.IPAddress = "192.0.2.10"
	_, err = p.pollingTargets.Update(t.Context(), database.DefaultClientID, found)
	require.NoError(t, err)
	p.reloadSNMPPoller(t.Context())
	require.Equal(t, map[string]polling.Rest{"renamed": ""}, p.rests(t), "another address makes it a person's own")
}

func TestNothingIsPromotedFromAnUnknownNetwork(t *testing.T) {
	p := newPolledTargets(t)
	device := sw("192.0.2.9", "switch")
	p.where.moveTo(siteA(), false)
	p.promoteDiscoveredDevices(t.Context(), []*discovery.DiscoveredDevice{device})
	require.Empty(t, listTargets(t, p.Server), "no sweep has ended here")
	p.where.absent = device.IP
	p.sweep(t, device)
	require.Empty(t, listTargets(t, p.Server), "the device was heard elsewhere")
}

// Targets from before targets had a network wait until a scan hears their device.
func TestAnEarlierTargetTakesTheNetworkOfItsDevice(t *testing.T) {
	const mac, stranger = "02:00:00:00:00:C1", "02:00:00:00:00:C2"
	p := newPolledTargets(t)
	remember := func(mac string, firstSeen time.Time) {
		require.NoError(t, p.db.Devices().Create(t.Context(), &database.Device{
			ID: mac, IPAddress: "192.0.2.9", MACAddress: mac, FirstSeen: firstSeen,
		}))
	}
	remember(mac, time.Now().Add(-time.Hour))
	for _, name := range []string{"answered first", "answered last", "never", "disabled"} {
		target := &polling.Target{
			ClientID:  database.DefaultClientID,
			Name:      name,
			IPAddress: "192.0.2.9",
			Found:     true,
			Enabled:   name != "disabled",
		}
		require.NoError(t, p.db.PollingTargets().Create(t.Context(), target))
		if name != "never" {
			require.NoError(t, p.db.PollingTargets().UpdateLastPoll(t.Context(), target.ClientID, target.ID, "ok", ""))
		}
		_, err := p.db.Exec(t.Context(),
			`UPDATE polling_targets SET last_success_at = '2026-12-01T00:00:00Z' WHERE name = 'answered first'`)
		require.NoError(t, err)
	}
	p.reloadSNMPPoller(t.Context())
	unheard := map[string]polling.Rest{
		"answered first": polling.RestUnheard, "answered last": polling.RestUnheard,
		"never": polling.RestUnheard, "disabled": polling.RestUnheard,
	}
	require.Equal(t, unheard, p.rests(t))

	remember(stranger, time.Now().Add(time.Hour))
	quiet := func(mac string) *discovery.DiscoveredDevice {
		return &discovery.DiscoveredDevice{IP: "192.0.2.9", MAC: mac}
	}
	p.sweep(t, quiet(stranger))
	require.Equal(t, unheard, p.rests(t), "another device has the address here")

	p.sweep(t, quiet(mac))
	unheard["answered last"] = polling.RestNone
	require.Equal(t, unheard, p.rests(t), "it need not answer SNMP")
	p.sweep(t, quiet(mac))
	require.Equal(t, unheard, p.rests(t), "one for each network")
}

// The record that a sweep stores is recognised by the MAC address that the sweep heard.
func TestAnEarlierTargetIsSettledByTheDeviceAsItIsStored(t *testing.T) {
	p := newPolledTargets(t)
	device := &discovery.DiscoveredDevice{
		IP:  "192.0.2.9",
		MAC: "02:00:00:00:AB:C1",
	} // as each system's reader spells it
	require.NoError(t, app.NewDeviceWriter(app.NewPersistence(p.db)).PersistSweep(t.Context(), discovery.DeviceSweep{
		At: time.Now(), Devices: []*discovery.DiscoveredDevice{device},
	}))
	require.NoError(t, p.db.PollingTargets().Create(t.Context(), &polling.Target{
		ClientID: database.DefaultClientID, Name: "earlier", IPAddress: "192.0.2.9", Found: true, Enabled: true,
	}))
	p.sweep(t, device)
	require.Equal(t, map[string]polling.Rest{"earlier": ""}, p.rests(t))
	require.Equal(t, device.MAC, listTargets(t, p.Server)[0].DeviceMAC)
}

// Seed has no MAC address of a device behind a router, so it cannot tell whether an
// earlier target is that device's.
func TestAnEarlierTargetBehindARouterRests(t *testing.T) {
	p := newPolledTargets(t)
	require.NoError(t, p.db.Devices().Create(t.Context(), &database.Device{
		IPAddress: "198.51.100.9", FirstSeen: time.Now().Add(-time.Hour),
	}))
	require.NoError(t, p.db.PollingTargets().Create(t.Context(), &polling.Target{
		ClientID: database.DefaultClientID, Name: "earlier", IPAddress: "198.51.100.9", Found: true, Enabled: true,
	}))
	p.sweep(t, sw("198.51.100.9", "routed"))
	require.Equal(t, map[string]polling.Rest{"earlier": polling.RestUnmatched, "routed": ""}, p.rests(t))
}

func TestARestingTargetIsNeitherUpNorDown(t *testing.T) {
	p := newPolledTargets(t)
	p.sweep(t, sw("192.0.2.9", "switch"))
	target := listTargets(t, p.Server)[0]
	require.NoError(
		t,
		p.db.PollingTargets().UpdateLastPoll(t.Context(), target.ClientID, target.ID, "error", "timeout"),
	)
	require.Len(t, p.awakeTargets(t), 1)
	p.moveTo(t, siteB())
	require.Empty(t, p.awakeTargets(t))
	require.Equal(t, polling.RestElsewhere, p.encodePollingTarget(target).Rest)
}

func (p *polledTargets) awakeTargets(t *testing.T) []*polling.Target {
	t.Helper()
	return awake(listTargets(t, p.Server), p.targetRest)
}

func TestASecondTargetForAnAddressIsRefused(t *testing.T) {
	w := httptest.NewRecorder()
	p := newPolledTargets(t)
	p.byHand(t, "192.0.2.9")
	err := p.pollingTargets.Create(t.Context(), &polling.Target{
		ClientID: database.DefaultClientID, Name: "again", IPAddress: "192.0.2.9",
	})
	writePollingError(w, httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", nil), err, "")
	require.Equal(t, http.StatusConflict, w.Code)
	require.Contains(t, w.Body.String(), "mine")
	require.False(t, slices.ContainsFunc(listTargets(t, p.Server), func(target *polling.Target) bool {
		return target.Name == "again"
	}))
}

func post(t *testing.T, pattern, path string, handler http.HandlerFunc, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	routed(pattern, handler)(rec, withClaim(httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))))
	return rec
}

func TestTargetsOfAnotherNetworkAreDeletedTogether(t *testing.T) {
	const path = pollingTargetsPath + "/delete-elsewhere"
	p := newPolledTargets(t)
	p.byHand(t, "198.51.100.7")
	p.sweep(
		t,
		sw("192.0.2.9", "one"),
		sw("192.0.2.10", "two"),
		sw("192.0.2.11", "not named"),
		sw("192.0.2.12", "paused"),
	)
	ids := map[string]string{}
	for _, target := range listTargets(t, p.Server) {
		ids[target.Name] = target.ID
	}
	paused, err := p.db.PollingTargets().Get(t.Context(), database.DefaultClientID, ids["paused"])
	require.NoError(t, err)
	paused.Enabled = false
	require.NoError(t, p.db.PollingTargets().Update(t.Context(), database.DefaultClientID, paused))
	body := fmt.Sprintf(`{"ids":[%q,%q,%q,%q,"unknown"]}`, ids["mine"], ids["one"], ids["two"], ids["paused"])

	rec := post(t, path, path, p.handlePollingTargetsElsewhere, body)
	require.JSONEq(t, `{"deleted":0}`, rec.Body.String(), "back on their network, they stay")
	p.moveTo(t, siteB())
	rec = post(t, path, path, p.handlePollingTargetsElsewhere, body)
	require.JSONEq(t, `{"deleted":2}`, rec.Body.String())
	require.Equal(t, map[string]polling.Rest{
		"mine": "", "not named": polling.RestElsewhere, "paused": polling.RestElsewhere,
	}, p.rests(t))
}

func TestAFoundTargetCanBeAskedOnEveryNetwork(t *testing.T) {
	const pattern = pollingTargetPath + "/everywhere"
	p := newPolledTargets(t)
	p.sweep(t, sw("198.51.100.9", "routed"))
	p.moveTo(t, siteB())
	id := listTargets(t, p.Server)[0].ID
	rec := post(t, pattern, pollingTargetsPath+"/"+id+"/everywhere", p.handlePollingTargetEverywhere, "")
	require.Equal(t, http.StatusOK, rec.Code)
	require.NotContains(t, rec.Body.String(), `"rest"`)
	require.Equal(t, map[string]polling.Rest{"routed": ""}, p.rests(t))
	p.sweep(t, sw("198.51.100.9", "other"))
	require.Len(t, listTargets(t, p.Server), 1, "a scan adds none beside it")
}

func TestTheListTellsWhatTheLicenceKeptOut(t *testing.T) {
	p := newPolledTargets(t)
	list := func() PollingTargetListResponse {
		rec := httptest.NewRecorder()
		p.handlePollingTargets(rec, withClaim(httptest.NewRequest(http.MethodGet, pollingTargetsPath, nil)))
		var resp PollingTargetListResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		return resp
	}
	many := make([]*discovery.DiscoveredDevice, 0, starterPollingTargets+2)
	for i := range cap(many) {
		address := fmt.Sprintf("192.0.2.%d", i+10)
		many = append(many, sw(address, address))
	}
	p.licenseMgr = licenseManagerAt(t, license.TierStarter)
	p.sweep(t, many...)
	resp := list()
	require.Equal(
		t,
		[]int{starterPollingTargets, starterPollingTargets, 2},
		[]int{resp.Count, resp.Limit, resp.PastLimit},
	)
	p.sweep(t, many[:3]...)
	require.Zero(t, list().PastLimit, "as the last scan found")
	p.licenseMgr = licenseManagerAt(t, license.TierPro)
	require.Zero(t, list().Limit)
}
