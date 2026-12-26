package api

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/discovery"
	"github.com/MustardSeedNetworks/seed/internal/discovery/enumerate"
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

// recordingScheduler has the ids of the targets that are polled.
type recordingScheduler struct {
	noopScheduler

	mu  sync.Mutex
	ids map[string]bool
}

func (r *recordingScheduler) Register(job scheduler.Job) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.ids[job.ID()] = true
}

func (r *recordingScheduler) Unregister(id string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.ids, id)
	return true
}

type polledTargets struct {
	*Server

	db    *database.DB
	where *place
	sched *recordingScheduler
}

func newPolledTargets(t *testing.T) *polledTargets {
	t.Helper()
	s, db := newPromotionTestServer(t)
	seedCredential(t, db, "cred-v2c", polling.CredentialKindV2c)
	p := &polledTargets{Server: s, db: db, where: at(siteA()), sched: &recordingScheduler{ids: map[string]bool{}}}
	s.where = p.where
	p.start(t)
	return p
}

// start is a start of Seed.
func (p *polledTargets) start(t *testing.T) {
	t.Helper()
	p.snmpPoller = snmppoller.NewPoller(p.pollerTargets(p.db.PollingTargets()), p.sched, nil)
	require.NoError(t, p.snmpPoller.Start(t.Context()))
	t.Cleanup(func() { _ = p.snmpPoller.Stop(context.Background()) })
}

func (p *polledTargets) moveTo(t *testing.T, here discovery.DeviceNetwork) {
	t.Helper()
	p.where.moveTo(here, false)
	p.reloadSNMPPoller(t.Context()) // as FollowNetwork's callback
}

func (p *polledTargets) sweep(t *testing.T, devices ...*discovery.DiscoveredDevice) {
	t.Helper()
	p.where.moveTo(p.where.Here(), true)
	p.promoteDiscoveredDevices(t.Context(), devices)
}

// rests is why each target rests, by its name; and checks that the poller agrees.
func (p *polledTargets) rests(t *testing.T) map[string]polling.Rest {
	t.Helper()
	rests := map[string]polling.Rest{}
	for _, target := range listTargets(t, p.Server) {
		rests[target.Name] = p.targetRest(target)
		require.Equal(t, rests[target.Name] == polling.RestNone, p.sched.ids["snmp:"+target.ID], target.Name)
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

func interfaceWithAnAddress(t *testing.T) string {
	t.Helper()
	interfaces, err := net.Interfaces()
	require.NoError(t, err)
	for _, candidate := range interfaces {
		addrs, addrErr := candidate.Addrs()
		if addrErr == nil && slices.ContainsFunc(addrs, func(addr net.Addr) bool {
			ipNet, ok := addr.(*net.IPNet)
			return ok && ipNet.IP.To4() != nil && !ipNet.IP.IsLoopback() && !ipNet.IP.IsLinkLocalUnicast()
		}) {
			return candidate.Name
		}
	}
	t.Skip("this computer has no IPv4 address")
	return ""
}

func TestThePollerFollowsTheNetwork(t *testing.T) {
	p := newPolledTargets(t)
	p.sweep(t, sw("192.0.2.9", "switch"))
	polled := func() int {
		p.sched.mu.Lock()
		defer p.sched.mu.Unlock()
		return len(p.sched.ids)
	}
	require.Equal(t, 1, polled())
	p.where.moveTo(siteB(), false)
	p.deviceDisc = enumerate.NewDeviceDiscovery(interfaceWithAnAddress(t)) // nobody looks up its gateway, or asks it
	t.Cleanup(p.deviceDisc.Stop)
	p.followNetwork()
	require.Eventually(t, func() bool { return polled() == 0 }, 10*time.Second, time.Millisecond)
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
		_, err := p.db.WriteConn().ExecContext(t.Context(),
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
