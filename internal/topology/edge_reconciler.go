package topology

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/engine"
	"github.com/MustardSeedNetworks/seed/internal/polling/observation"
)

// EdgeReconcilerName is the engine identifier.
const EdgeReconcilerName = "topology-edge-reconciler"

// edgeHighWaterKey is the settings key holding the latest ObservedAt
// the edge reconciler has already processed across all neighbor kinds.
const edgeHighWaterKey = "topology.edge.high_water"

// neighborKinds enumerates every observation kind the edge
// reconciler consumes. lldp/cdp/fdp are wire-distinct discovery
// protocols that all converge on the same edge graph; reconciling
// across all three in one engine keeps the high-water mark coherent.
// Declared as a function (rather than a package var) so the linter
// doesn't flag a global; the caller pattern is `for _, k := range neighborKinds()`.
func neighborKinds() []string { return []string{"lldp", "cdp", "fdp"} }

// edgeStore is the narrowed repo surface the edge reconciler uses.
type edgeStore interface {
	NodeIDForTarget(ctx context.Context, clientID, targetID string) (string, error)
	NodeIDForSysName(ctx context.Context, clientID, sysName string) (string, error)
	// NodeForMAC resolves a learned MAC to its node and that node's
	// interface name; the fdb pass has no sysName to work with.
	NodeForMAC(ctx context.Context, clientID, mac string) (string, string, error)
	// ListInterfaces is the if_table the local port of every edge is
	// named through; see [portNamer].
	ListInterfaces(ctx context.Context, nodeID string) ([]*Interface, error)
	ListLinks(ctx context.Context, nodeID string) ([]*Link, error)
	UpsertLink(ctx context.Context, link *Link) error
}

// EdgeReconciler turns lldp/cdp/fdp neighbor observations and
// forwarding-database observations into topology_links. Only emits edges when both endpoints map to a
// known topology node — orphan neighbors (where the remote isn't
// polled) are skipped with a debug log. Stage B may introduce
// "ghost" nodes for orphan neighbors once the operator UI needs
// them.
type EdgeReconciler struct {
	obs      observationsReader
	store    edgeStore
	settings settingsKV
	logger   *slog.Logger
	now      func() time.Time
	interval time.Duration
	tracker  *tickTracker

	mu      sync.Mutex
	started bool
	stopped bool
	cancel  context.CancelFunc
	wg      sync.WaitGroup
}

// EdgeConfig wires the edge reconciler.
type EdgeConfig struct {
	Observations observationsReader
	Store        edgeStore
	Settings     settingsKV
	Logger       *slog.Logger
	Now          func() time.Time
	Interval     time.Duration
}

// NewEdgeReconciler returns an unstarted reconciler.
func NewEdgeReconciler(cfg EdgeConfig) (*EdgeReconciler, error) {
	if cfg.Observations == nil {
		return nil, errors.New("topology: edge Observations required")
	}
	if cfg.Store == nil {
		return nil, errors.New("topology: edge Store required")
	}
	if cfg.Settings == nil {
		return nil, errors.New("topology: edge Settings required")
	}
	d := applyDefaults(cfg.Logger, cfg.Now, cfg.Interval)
	return &EdgeReconciler{
		obs:      cfg.Observations,
		store:    cfg.Store,
		settings: cfg.Settings,
		logger:   d.logger,
		now:      d.now,
		interval: d.interval,
		tracker:  newTickTracker(d.interval, d.now),
	}, nil
}

// Name implements [engine.Engine].
func (*EdgeReconciler) Name() string { return EdgeReconcilerName }

// Status implements [engine.Reporter].
func (r *EdgeReconciler) Status() engine.Status {
	r.mu.Lock()
	stopped := r.stopped
	r.mu.Unlock()
	return r.tracker.status(stopped)
}

// Start kicks off the reconcile loop. Idempotent.
func (r *EdgeReconciler) Start(ctx context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.started {
		return nil
	}
	loopCtx, cancel := context.WithCancel(ctx)
	r.cancel = cancel
	r.started = true
	r.wg.Add(1)
	go r.loop(loopCtx)
	r.logger.InfoContext(ctx, "edge reconciler started", "interval", r.interval)
	return nil
}

// Stop terminates the reconcile loop. Honors ctx deadline.
func (r *EdgeReconciler) Stop(ctx context.Context) error {
	r.mu.Lock()
	if !r.started {
		r.mu.Unlock()
		return nil
	}
	r.started = false
	r.stopped = true
	if r.cancel != nil {
		r.cancel()
	}
	r.mu.Unlock()

	doneCh := make(chan struct{})
	go func() {
		r.wg.Wait()
		close(doneCh)
	}()
	select {
	case <-doneCh:
	case <-ctx.Done():
		return ctx.Err()
	}
	r.logger.InfoContext(ctx, "edge reconciler stopped")
	return nil
}

func (r *EdgeReconciler) loop(ctx context.Context) {
	defer r.wg.Done()
	t := time.NewTicker(r.interval)
	defer t.Stop()
	if err := r.ReconcileOnce(ctx); err != nil {
		r.logger.WarnContext(ctx, "edge reconcile failed", "error", err)
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := r.ReconcileOnce(ctx); err != nil {
				r.logger.WarnContext(ctx, "edge reconcile failed", "error", err)
			}
		}
	}
}

// ReconcileOnce processes one batch across all neighbor kinds.
// Iterating per-kind keeps the SQL filters indexed (snmp_observations
// has an idx on (client_id, kind, observed_at)).
func (r *EdgeReconciler) ReconcileOnce(ctx context.Context) error {
	err := r.reconcileOnceInner(ctx)
	r.tracker.recordTick(err)
	return err
}

func (r *EdgeReconciler) reconcileOnceInner(ctx context.Context) error {
	since, err := r.loadHighWater(ctx)
	if err != nil {
		return fmt.Errorf("load high-water: %w", err)
	}

	var maxObservedAt time.Time
	failed := false
	totalLinks := 0
	for _, kind := range neighborKinds() {
		count, kindMax, kindErr := r.reconcileKind(ctx, kind, since)
		if kindErr != nil {
			r.logger.WarnContext(ctx, "edge reconcile kind failed",
				"kind", kind, "error", kindErr)
			failed = true
			continue
		}
		totalLinks += count
		if kindMax.After(maxObservedAt) {
			maxObservedAt = kindMax
		}
	}
	fdbLinks, fdbErr := r.reconcileFDB(ctx)
	if fdbErr != nil {
		r.logger.WarnContext(ctx, "edge reconcile fdb failed", "error", fdbErr)
	}
	totalLinks += fdbLinks
	r.logger.DebugContext(ctx, "edge reconcile pass",
		"links", totalLinks, "fdb_links", fdbLinks, "max_observed_at", maxObservedAt)

	// A kind that failed to list may hold rows the empty ones do not.
	if maxObservedAt.IsZero() && !failed {
		maxObservedAt = observation.AfterEmptyScan(since, r.now())
	}
	if !maxObservedAt.IsZero() {
		if saveErr := r.saveHighWater(ctx, maxObservedAt); saveErr != nil {
			return fmt.Errorf("save high-water: %w", saveErr)
		}
	}
	return nil
}

// reconcileKind processes one observation kind. Returns the link
// count and the newest ObservedAt across the batch.
func (r *EdgeReconciler) reconcileKind(
	ctx context.Context,
	kind string,
	since time.Time,
) (int, time.Time, error) {
	observations, err := r.obs.List(ctx, observation.Since(kind, since, r.now(), defaultBatchLimit))
	if err != nil {
		return 0, time.Time{}, fmt.Errorf("list %s observations: %w", kind, err)
	}

	var maxAt time.Time
	count := 0
	for _, obs := range observations {
		if obs.ObservedAt.After(maxAt) {
			maxAt = obs.ObservedAt
		}
		sourceNodeID, lookupErr := r.store.NodeIDForTarget(ctx, obs.ClientID, obs.TargetID)
		if lookupErr != nil {
			if errors.Is(lookupErr, ErrTopologyNodeNotFound) {
				continue
			}
			r.logger.WarnContext(ctx, "edge: source node lookup failed",
				"kind", kind, "target_id", obs.TargetID, "error", lookupErr)
			continue
		}
		count += r.applyObservation(ctx, obs, kind, sourceNodeID)
	}
	return count, maxAt, nil
}

// neighborRecord captures the fields needed to materialize one edge.
// Common to lldp + cdp + fdp; the per-kind decoder fills it in.
type neighborRecord struct {
	localInterface  string
	remoteName      string
	remoteInterface string
}

// applyObservation decodes the observation payload, resolves each
// neighbor's node, and upserts an edge. Returns the count of edges
// that landed.
func (r *EdgeReconciler) applyObservation(
	ctx context.Context,
	obs *observation.SNMPObservation,
	kind string,
	sourceNodeID string,
) int {
	neighbors, decodeErr := decodeNeighbors(kind, obs.PayloadJSON, r.portNamesFor(ctx, sourceNodeID))
	if decodeErr != nil {
		r.logger.WarnContext(ctx, "edge: decode payload failed",
			"kind", kind, "target_id", obs.TargetID, "error", decodeErr)
		return 0
	}
	count := 0
	for _, n := range neighbors {
		if n.remoteName == "" {
			continue
		}
		remoteNodeID, lookupErr := r.store.NodeIDForSysName(ctx, obs.ClientID, n.remoteName)
		if lookupErr != nil {
			// Skip orphan neighbors. A future stage may introduce
			// ghost nodes; V1.0 needs both endpoints already known.
			continue
		}
		linkID := linkIDFor(sourceNodeID, n.localInterface, remoteNodeID, n.remoteInterface)
		evidence, _ := json.Marshal(map[string]string{
			"kind":          kind,
			"source_target": obs.TargetID,
			"remote_name":   n.remoteName,
		})
		link := &Link{
			ID:              linkID,
			SourceNodeID:    sourceNodeID,
			TargetNodeID:    remoteNodeID,
			SourceInterface: n.localInterface,
			TargetInterface: n.remoteInterface,
			LinkType:        kind,
			Status:          "up",
			LastSeen:        obs.ObservedAt,
			EvidenceJSON:    string(evidence),
		}
		if upsertErr := r.store.UpsertLink(ctx, link); upsertErr != nil {
			r.logger.WarnContext(ctx, "edge: link upsert failed",
				"kind", kind, "link_id", linkID, "error", upsertErr)
			continue
		}
		count++
	}
	return count
}

// linkIDFor derives a stable ID from the sorted node-pair so that
// observations from either side of the cable upsert to the same
// row. Interfaces are intentionally NOT part of the ID — LLDP/CDP
// report local-port labels (ifIndex, descriptor, alias) differently
// across vendors, and two observations of the same physical cable
// often disagree on which label to use. Keying by node-pair only
// has the side-effect that parallel cables between the same two
// nodes collapse into one row; refinement to per-port granularity
// is tracked for Stage A4-bis once iftable-derived port identity
// is reliable across vendors.
func linkIDFor(sourceNodeID, _, remoteNodeID, _ string) string {
	a, b := sourceNodeID, remoteNodeID
	if a > b {
		a, b = b, a
	}
	h := sha256.New()
	h.Write([]byte(a))
	h.Write([]byte{0x00})
	h.Write([]byte(b))
	return "link-" + hex.EncodeToString(h.Sum(nil))[:16]
}

// lldpPayload mirrors the lldp.Observation JSON shape.
type lldpPayload struct {
	Neighbors []lldpNeighbor `json:"Neighbors"`
}

type lldpNeighbor struct {
	LocalPortNum         uint32 `json:"LocalPortNum"`
	LocalPortIDSubtype   int    `json:"LocalPortIDSubtype"`
	LocalPortID          string `json:"LocalPortID"`
	LocalPortDescription string `json:"LocalPortDescription"`
	PortID               string `json:"PortID"`
	PortDescription      string `json:"PortDescription"`
	SysName              string `json:"SysName"`
}

// cdpPayload mirrors the cdp.Observation JSON shape (also used for fdp).
type cdpPayload struct {
	Neighbors []struct {
		LocalIfIndex uint32 `json:"LocalIfIndex"`
		DeviceID     string `json:"DeviceID"`
		DevicePort   string `json:"DevicePort"`
	} `json:"Neighbors"`
}

// decodeNeighbors extracts the per-kind payload and returns a
// uniform slice of neighborRecord. Unknown kinds yield an error
// because the reconciler should only see kinds it advertised.
func decodeNeighbors(kind, raw string, ports portNamer) ([]neighborRecord, error) {
	switch kind {
	case "lldp":
		var p lldpPayload
		if err := json.Unmarshal([]byte(raw), &p); err != nil {
			return nil, err
		}
		out := make([]neighborRecord, 0, len(p.Neighbors))
		for _, n := range p.Neighbors {
			out = append(out, neighborRecord{
				localInterface:  ports.lldpLocal(n),
				remoteName:      n.SysName,
				remoteInterface: firstNonEmpty(n.PortDescription, n.PortID),
			})
		}
		return out, nil
	case "cdp", "fdp":
		var p cdpPayload
		if err := json.Unmarshal([]byte(raw), &p); err != nil {
			return nil, err
		}
		out := make([]neighborRecord, 0, len(p.Neighbors))
		for _, n := range p.Neighbors {
			out = append(out, neighborRecord{
				localInterface:  ports.name(n.LocalIfIndex),
				remoteName:      n.DeviceID,
				remoteInterface: n.DevicePort,
			})
		}
		return out, nil
	default:
		return nil, fmt.Errorf("edge reconciler: unknown kind %q", kind)
	}
}

// portNamer renders a node's local port the one way every pass must
// render it: the fdb pass compares its own names against the names
// the neighbor pass already wrote, so the two cannot be allowed to
// drift (seed#2455). One if_table read per source node per pass —
// the neighbor and fdb passes each build one and reuse it for every
// neighbor of that node.
//
// The rendering rule is ifDescr first, ifName second, because that
// is the long form the remote end of the same cable reports
// (lldpRemPortDesc, cdpCacheDevicePort: "GigabitEthernet1/0/11", not
// "Gi1/0/11") and the form NetAlly Link-Live shows. [NodeForMAC]
// resolves the far end of an fdb edge by the same rule, so a link
// row never mixes the two vocabularies.
//
// [portNamer.name] takes a real ifIndex: the fdb pass's
// dot1dBasePortIfIndex and cdp/fdp's cdpInterfaceIfIndex. LLDP's
// lldpLocPortNum is one only on Cisco; on HP, Aruba and Juniper it
// is a bridge-port or vendor-local number that names the wrong row,
// so LLDP goes through [portNamer.lldpLocal] (seed#2602).
type portNamer struct {
	names map[uint32]string
	// byLabel maps an ifDescr or ifName to the rendered name of its
	// row. A label two rows share is left out: it names neither.
	byLabel map[string]string
}

// portNamesFor reads the node's if_table once. A read failure or an
// empty table yields an empty namer, which labels every port
// ifIndex-N — what every pass did before seed#2455.
func (r *EdgeReconciler) portNamesFor(ctx context.Context, nodeID string) portNamer {
	ifaces, err := r.store.ListInterfaces(ctx, nodeID)
	if err != nil {
		r.logger.WarnContext(ctx, "edge: interface list failed",
			"node_id", nodeID, "error", err)
		return portNamer{}
	}
	names := make(map[uint32]string, len(ifaces))
	byLabel := make(map[string]string, len(ifaces))
	ambiguous := make(map[string]bool)
	for _, iface := range ifaces {
		name := firstNonEmpty(iface.IfDescr, iface.IfName)
		if name == "" {
			continue
		}
		names[iface.IfIndex] = name
		for _, label := range []string{iface.IfDescr, iface.IfName} {
			if prev, seen := byLabel[label]; seen && prev != name {
				ambiguous[label] = true
			}
			if label != "" {
				byLabel[label] = name
			}
		}
	}
	for label := range ambiguous {
		delete(byLabel, label)
	}
	return portNamer{names: names, byLabel: byLabel}
}

// name returns the interface's own name, or ifIndex-N when the
// if_table has no row for that index — an unpolled switch, a port
// added since the last iftable poll, or a vendor whose
// lldpLocPortNum is not an ifIndex at all.
func (p portNamer) name(ifIndex uint32) string {
	if name, ok := p.names[ifIndex]; ok {
		return name
	}
	return fmt.Sprintf("ifIndex-%d", ifIndex)
}

// LLDP-MIB LldpPortIdSubtype values whose lldpLocPortId is a port
// name rather than a MAC, a network address or a circuit id.
const (
	lldpPortIDInterfaceAlias = 1
	lldpPortIDInterfaceName  = 5
	lldpPortIDLocal          = 7
)

// lldpLocal names the local end of an LLDP neighbor from the agent's
// own lldpLocPortTable row: the row of the if_table that carries its
// lldpLocPortDesc or lldpLocPortId, rendered the way [portNamer.name]
// renders it so the fdb pass's labels still compare equal; failing
// that, the agent's label as given. Only a neighbor with no
// lldpLocPortTable name falls back to reading lldpLocPortNum as an
// ifIndex, which is right on Cisco and what every pass did before
// seed#2602.
func (p portNamer) lldpLocal(n lldpNeighbor) string {
	labels := []string{n.LocalPortDescription}
	switch n.LocalPortIDSubtype {
	case lldpPortIDInterfaceAlias, lldpPortIDInterfaceName, lldpPortIDLocal:
		labels = append(labels, n.LocalPortID)
	}
	for _, label := range labels {
		if name, ok := p.byLabel[label]; ok {
			return name
		}
	}
	if label := firstNonEmpty(labels...); label != "" {
		return label
	}
	return p.name(n.LocalPortNum)
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func (r *EdgeReconciler) loadHighWater(ctx context.Context) (time.Time, error) {
	return r.loadHighWaterAt(ctx, edgeHighWaterKey)
}

func (r *EdgeReconciler) loadHighWaterAt(ctx context.Context, key string) (time.Time, error) {
	raw, err := r.settings.GetWithDefault(ctx, key, "")
	if err != nil {
		return time.Time{}, err
	}
	if raw == "" {
		return time.Time{}, nil
	}
	parsed, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		return time.Time{}, fmt.Errorf("parse edge high-water %q: %w", raw, err)
	}
	return parsed, nil
}

func (r *EdgeReconciler) saveHighWater(ctx context.Context, t time.Time) error {
	return r.saveHighWaterAt(ctx, edgeHighWaterKey, t)
}

func (r *EdgeReconciler) saveHighWaterAt(ctx context.Context, key string, t time.Time) error {
	return r.settings.Set(ctx, key, t.UTC().Format(time.RFC3339Nano))
}
