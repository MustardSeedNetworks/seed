package api

import (
	"context"
	"sync"

	"github.com/MustardSeedNetworks/roots/pkg/supervise"
	"github.com/MustardSeedNetworks/roots/pkg/update"

	"github.com/MustardSeedNetworks/seed/internal/logging"
	"github.com/MustardSeedNetworks/seed/internal/platform/outbox"
	"github.com/MustardSeedNetworks/seed/internal/reporting"
	wificapture "github.com/MustardSeedNetworks/seed/internal/wifi/capture"
	"github.com/MustardSeedNetworks/seed/internal/wifi/radio"
	"github.com/MustardSeedNetworks/seed/internal/wifi/visibility"
)

// BackgroundComponents holds the long-lived components that own real background
// lifecycle (Start/Stop). Stateless request/response logic lives in the handlers
// and the api service groupings, built directly from the feature packages; only
// components that own background work belong here: the report scheduler
// (internal/reporting), the Wi-Fi airspace visibility loop
// (internal/wifi/visibility), the monitor-mode capture producer that feeds it
// (internal/wifi/capture), and the transactional-outbox relay that drains durable
// events to the bus (internal/platform/outbox, ADR-0017).
//
// The outbox relay and the capture are created during server init (one needs the
// event bus, the other the license and the interface approvals) rather than in
// the cmd-layer constructor, so they are wired onto this struct after
// construction.
type BackgroundComponents struct {
	Reporting      *reporting.Service
	WiFiVisibility *visibility.Service
	WiFiCapture    *wificapture.Controller
	// WiFiCards is what gave a card back at start-up, so that a capture knows.
	WiFiCards *radio.Radio
	Outbox    *outbox.Relay
	// UpdateChecker looks for a newer release while the operator has turned
	// checking on (ADR-0037). Built during server init, like Outbox.
	UpdateChecker *update.Checker

	// mu guards what follows: Start runs in the server's goroutine, Stop in the one that ends it.
	mu      sync.Mutex
	group   *supervise.Group
	stopped bool
}

// backgroundRestarts is how many times a faulted background loop is restarted
// before the group gives up on it. All four loops are resumable — tickers and a
// frame reader, none of them carrying state between iterations — so a transient
// fault should not cost the daemon its reporting, its airspace view or its
// durable-event delivery for the rest of its life. A loop that faults every
// time stops after this many tries rather than spinning, leaving the one line
// the supervisor logs.
const backgroundRestarts = 3

// Load reads what the components need. It fails startup: an unreadable template
// directory or schedule table is a misconfigured install, not a fault to
// recover from. It comes before the server listens.
func (b *BackgroundComponents) Load(ctx context.Context) error {
	if b.Reporting == nil {
		return nil
	}
	return b.Reporting.Load(ctx)
}

// Start runs every configured component as a supervised worker (#2748), unless
// [BackgroundComponents.Stop] was called before. [Server.Start] calls it once the
// server serves, because the components save things. Before
// this each component spawned its own goroutine, so a panic anywhere in a
// background loop took the daemon down with it; now the supervisor recovers it,
// logs one line naming the worker, and restarts the loop.
//
// Registration order is the reverse of the stop order the components need,
// because supervise.Group.Stop cancels workers last-registered-first: capture
// (the producer) stops before the visibility loop it feeds, and the outbox
// relay — the last thing still able to deliver an event — stops first.
func (b *BackgroundComponents) Start(ctx context.Context) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.stopped {
		return
	}

	group := supervise.New(logging.GetLogger())
	if b.WiFiVisibility != nil {
		group.Add("wifi-visibility", supervise.RestartN(backgroundRestarts), b.WiFiVisibility.Run)
	}
	if b.Reporting != nil {
		group.Add("reporting", supervise.RestartN(backgroundRestarts), b.Reporting.Run)
	}
	if b.WiFiCapture != nil {
		group.Add("wifi-capture", supervise.RestartN(backgroundRestarts), b.WiFiCapture.Run)
	}
	if b.Outbox != nil {
		group.Add("outbox", supervise.RestartN(backgroundRestarts), b.Outbox.Run)
	}
	if b.UpdateChecker != nil {
		group.Add("update-check", supervise.RestartN(backgroundRestarts), startUpdateCheck(b.UpdateChecker))
	}
	b.group = group
	group.Start(ctx)
}

// Stop cancels the supervised workers in reverse registration order and blocks
// until each has exited. It runs after the HTTP drain (slice 1 of #2748), so a
// request in flight still reaches live components. Safe when Start was never
// called. Once ctx ends it returns without the workers that have not exited.
func (b *BackgroundComponents) Stop(ctx context.Context) error {
	b.mu.Lock()
	group := b.group
	b.group, b.stopped = nil, true
	b.mu.Unlock()
	if group == nil {
		return nil
	}
	if err := group.Stop(ctx); err != nil {
		logging.GetLogger().WarnContext(ctx, "background components did not stop cleanly", "error", err.Error())
	}
	return nil
}
