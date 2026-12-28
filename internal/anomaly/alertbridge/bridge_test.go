package alertbridge_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/alerts"
	"github.com/MustardSeedNetworks/seed/internal/anomaly"
	"github.com/MustardSeedNetworks/seed/internal/anomaly/alertbridge"
	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/database/dbtest"
	discoveryanomaly "github.com/MustardSeedNetworks/seed/internal/discovery/anomaly"
	snmpanomaly "github.com/MustardSeedNetworks/seed/internal/polling/snmp/anomaly"
	wifianomaly "github.com/MustardSeedNetworks/seed/internal/wifi/anomaly"
)

// at is minutes after the fixed start of every test's clock.
func at(minutes int) time.Time {
	return time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC).Add(time.Duration(minutes) * time.Minute)
}

func fcsDetection() anomaly.Detection {
	return anomaly.Detection{
		DefKey:  snmpanomaly.DefFCSErrors,
		Source:  anomaly.SourceSNMP,
		Subject: anomaly.SubjectRef{Kind: anomaly.SubjectInterface, ID: "t-1/Gi0/1"},
		Evidence: map[string]string{
			anomaly.EvidenceFinding: "Gi0/1: 40 FCS errors a minute, threshold 10.",
			anomaly.EvidenceDevice:  "core-sw1",
			anomaly.EvidenceTarget:  "t-1",
		},
	}
}

func fcsDef(t *testing.T) anomaly.Def {
	t.Helper()
	for _, d := range snmpanomaly.Defs() {
		if d.ID == snmpanomaly.DefFCSErrors {
			return d
		}
	}
	t.Fatal("no FCS def in the SNMP catalog")
	return anomaly.Def{}
}

// TestAlert holds the alert to the copy rules: the title says what happened
// and where, the message says what was measured, why it matters and what to
// check, all from the one catalog entry; the rule is the def id and the source
// the device, which correlation and device groups key on.
func TestAlert(t *testing.T) {
	t.Parallel()
	def := fcsDef(t)
	d := fcsDetection()
	d.Evidence[anomaly.EvidenceRestore] = "for a restart only"
	rec := anomaly.Record{
		ID:     anomaly.RecordID(d.DefKey, d.Subject),
		Source: anomaly.SourceSNMP,
		Anomaly: anomaly.Anomaly{
			DefKey: d.DefKey, Severity: anomaly.SeverityWarning, Subject: d.Subject,
			Evidence: d.Evidence, FirstSeen: at(0),
		},
	}
	a := alertbridge.Alert(def, rec)

	want := alerts.Alert{
		Type:      alerts.TypeSystem,
		Severity:  alerts.SeverityWarning,
		Title:     def.Title + ": core-sw1/Gi0/1",
		Message:   "Gi0/1: 40 FCS errors a minute, threshold 10. " + def.Impact + " " + def.Recommendation,
		Source:    "t-1",
		Rule:      snmpanomaly.DefFCSErrors,
		AnomalyID: "snmp-fcs-errors|interface|t-1/Gi0/1",
		CreatedAt: at(0),
	}
	if a.Type != want.Type || a.Severity != want.Severity || a.Title != want.Title ||
		a.Message != want.Message || a.Source != want.Source || a.Rule != want.Rule ||
		a.AnomalyID != want.AnomalyID || !a.CreatedAt.Equal(want.CreatedAt) {
		t.Errorf("alert = %+v\nwant  %+v", *a, want)
	}
	var meta map[string]string
	if err := json.Unmarshal([]byte(a.Metadata), &meta); err != nil {
		t.Fatalf("metadata: %v", err)
	}
	if meta[alerts.AnomalySubjectKind] != "interface" || meta[alerts.AnomalySubjectID] != "t-1/Gi0/1" ||
		meta[anomaly.EvidenceTarget] != "t-1" || meta[anomaly.EvidenceFinding] == "" {
		t.Errorf("metadata = %v", meta)
	}
	if _, shown := meta[anomaly.EvidenceRestore]; shown {
		t.Errorf("the alert holds what only a restart needs: %v", meta)
	}
}

// TestAlertWithoutSourceEvidence: a source that sets none of the shared
// evidence keys still gets a worded alert, named by its subject.
func TestAlertWithoutSourceEvidence(t *testing.T) {
	t.Parallel()
	def := anomaly.Def{
		ID: "x", Category: anomaly.CategorySecurity, Title: "Open network",
		Impact: "Traffic is cleartext.", Recommendation: "Enable WPA3.",
	}
	rec := anomaly.Record{ID: "x|ssid|guest", Anomaly: anomaly.Anomaly{
		Subject: anomaly.SubjectRef{Kind: anomaly.SubjectSSID, ID: "guest"}, Severity: anomaly.SeverityCritical,
	}}
	a := alertbridge.Alert(def, rec)
	if a.Title != "Open network: guest" || a.Source != "guest" || a.Type != alerts.TypeSecurity ||
		a.Message != "Traffic is cleartext. Enable WPA3." {
		t.Errorf("alert = %+v", *a)
	}
}

type harness struct {
	db     *database.DB
	bridge *alertbridge.Bridge
}

func newHarness(t *testing.T) harness {
	t.Helper()
	db, err := database.Open(dbtest.Path(t))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	b, err := alertbridge.New(db.Alerts(), db.Alerts(), nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return harness{db: db, bridge: b}
}

// coordinator is one daemon lifetime over the shared database: a fresh engine
// over the merged SNMP, Wi-Fi and duplicate-IP catalog, loaded from the store when load is
// set, with the bridge connected.
func (h harness) coordinator(t *testing.T, load bool) *anomaly.Coordinator {
	t.Helper()
	defs := slices.Concat(snmpanomaly.Defs(), wifianomaly.Defs(), discoveryanomaly.Defs())
	cat, err := anomaly.NewCatalog(defs...)
	if err != nil {
		t.Fatalf("catalog: %v", err)
	}
	c := anomaly.NewCoordinator(anomaly.NewEngine(cat), h.db.Anomalies())
	if load {
		if _, loadErr := c.Load(context.Background()); loadErr != nil {
			t.Fatalf("Load: %v", loadErr)
		}
	}
	c.SetAlertSink(h.bridge)
	return c
}

func (h harness) alerts(t *testing.T) []*alerts.Alert {
	t.Helper()
	all, err := h.db.Alerts().List(context.Background(), alerts.ListOptions{})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	return all
}

func open(all []*alerts.Alert) int {
	n := 0
	for _, a := range all {
		if !a.Resolved {
			n++
		}
	}
	return n
}

func observe(t *testing.T, c *anomaly.Coordinator, d anomaly.Detection, minutes int) {
	t.Helper()
	if err := c.Observe(context.Background(), d, at(minutes)); err != nil {
		t.Fatalf("Observe at %d min: %v", minutes, err)
	}
}

// openAcrossRestarts observes one instance in three daemon lifetimes; the
// last one's load of the anomaly store failed, so its engine is empty.
func openAcrossRestarts(t *testing.T, h harness) {
	t.Helper()
	for i, load := range []bool{true, true, false} {
		observe(t, h.coordinator(t, load), fcsDetection(), i)
	}
}

// clearThenRecur clears the instance, then raises it again after a restart.
func clearThenRecur(t *testing.T, h harness) {
	t.Helper()
	c := h.coordinator(t, true)
	observe(t, c, fcsDetection(), 0)
	if _, err := c.Prune(context.Background(), anomaly.SourceSNMP, at(60)); err != nil {
		t.Fatalf("Prune: %v", err)
	}
	if got := open(h.alerts(t)); got != 0 {
		t.Fatalf("open alerts after clear = %d, want 0", got)
	}
	observe(t, h.coordinator(t, true), fcsDetection(), 120)
}

// wifiOnly observes an instance of a Wi-Fi type, which has not opted in.
func wifiOnly(t *testing.T, h harness) {
	t.Helper()
	observe(t, h.coordinator(t, true), anomaly.Detection{
		DefKey:  wifianomaly.Defs()[0].ID,
		Source:  anomaly.SourceWiFi,
		Subject: anomaly.SubjectRef{Kind: anomaly.SubjectBSSID, ID: "aa:bb"},
	}, 0)
}

func duplicateIPDetection() anomaly.Detection {
	return anomaly.Detection{
		DefKey:  discoveryanomaly.DefDuplicateIP,
		Source:  anomaly.SourceWired,
		Subject: anomaly.SubjectRef{Kind: anomaly.SubjectAddress, ID: "10.0.0.5"},
		Evidence: map[string]string{
			anomaly.EvidenceFinding: "10.0.0.5 is answered by 2 hardware addresses.",
			anomaly.EvidenceTarget:  "10.0.0.5",
		},
	}
}

// duplicateIPAcrossRestarts observes a type that alerts at every tier in
// three daemon lifetimes, the last with an empty engine.
func duplicateIPAcrossRestarts(t *testing.T, h harness) {
	t.Helper()
	for i, load := range []bool{true, true, false} {
		observe(t, h.coordinator(t, load), duplicateIPDetection(), i)
	}
}

// duplicateIPCleared opens a duplicate IP, then clears it after a restart.
func duplicateIPCleared(t *testing.T, h harness) {
	t.Helper()
	observe(t, h.coordinator(t, true), duplicateIPDetection(), 0)
	if _, err := h.coordinator(t, true).ResolveSubject(
		context.Background(), duplicateIPDetection().Subject, at(10),
	); err != nil {
		t.Fatalf("ResolveSubject: %v", err)
	}
}

// TestBridgeLifecycle runs the bridge against the real alert and anomaly
// stores across daemon restarts.
func TestBridgeLifecycle(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		started   bool
		run       func(t *testing.T, h harness)
		wantTotal int
		wantOpen  int
	}{
		{"an open instance raises one alert across restarts", true, openAcrossRestarts, 1, 1},
		{"clearing resolves the alert, and a recurrence raises a new one", true, clearThenRecur, 2, 1},
		{"a source that has not opted in raises nothing", true, wifiOnly, 0, 0},
		{"below Pro, an every-tier type raises one alert across restarts", false, duplicateIPAcrossRestarts, 1, 1},
		{"below Pro, clearing an every-tier type resolves its alert", false, duplicateIPCleared, 1, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h := newHarness(t)
			if tt.started {
				if err := h.bridge.Start(context.Background()); err != nil {
					t.Fatalf("Start: %v", err)
				}
			}
			tt.run(t, h)
			all := h.alerts(t)
			if len(all) != tt.wantTotal || open(all) != tt.wantOpen {
				t.Errorf("alerts total/open = %d/%d, want %d/%d", len(all), open(all), tt.wantTotal, tt.wantOpen)
			}
		})
	}
}

// TestBridgeEscalates: a disk crossing from high to critical raises its open
// alert to critical and records the severity it had, as the old pipeline's
// separate critical alert did; falling back does not lower it.
func TestBridgeEscalates(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	if err := h.bridge.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	disk := func(sev anomaly.Severity) anomaly.Detection {
		return anomaly.Detection{
			DefKey: snmpanomaly.DefHighDisk, Source: anomaly.SourceSNMP, Severity: sev,
			Subject:  anomaly.SubjectRef{Kind: anomaly.SubjectDevice, ID: "t-1/storage/2"},
			Evidence: map[string]string{anomaly.EvidenceTarget: "t-1"},
		}
	}
	c := h.coordinator(t, true)
	observe(t, c, disk(""), 0)
	observe(t, c, disk(anomaly.SeverityCritical), 1)
	observe(t, c, disk(""), 2)

	all := h.alerts(t)
	if len(all) != 1 {
		t.Fatalf("alerts = %d, want 1", len(all))
	}
	a := all[0]
	var meta map[string]string
	if err := json.Unmarshal([]byte(a.Metadata), &meta); err != nil {
		t.Fatalf("metadata: %v", err)
	}
	if a.Severity != alerts.SeverityCritical || meta[alerts.AnomalyPreviousSeverity] != alerts.SeverityWarning ||
		meta[alerts.AnomalySeverityRaisedAt] != at(1).Format(time.RFC3339) {
		t.Errorf("severity %q, metadata %v; want critical, raised from warning at %s",
			a.Severity, meta, at(1).Format(time.RFC3339))
	}
}

// TestBridgeRaisesNothingUntilStarted is the tier gate: below Pro the engine
// registry never starts the bridge, so an instance of a raising type that does
// not alert at every tier stays an anomaly and never becomes an alert.
func TestBridgeRaisesNothingUntilStarted(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	observe(t, h.coordinator(t, true), fcsDetection(), 0)
	if got := len(h.alerts(t)); got != 0 {
		t.Errorf("alerts = %d before Start, want 0", got)
	}
}

func TestNewRequiresStores(t *testing.T) {
	t.Parallel()
	if _, err := alertbridge.New(nil, nil, nil); err == nil {
		t.Error("New(nil, nil) succeeded")
	}
}

type failingWriter struct{ err error }

func (f failingWriter) Create(context.Context, *alerts.Alert) error { return f.err }

type noResolver struct{}

func (noResolver) ResolveAnomalies(context.Context, []string, time.Time) (int64, error) {
	return 0, nil
}

func (noResolver) EscalateAnomaly(context.Context, string, string, []string, time.Time) (bool, error) {
	return false, nil
}

// TestRaiseErrors: an already-open alert is the expected outcome of a
// re-raise, not a failure; any other write error is returned.
func TestRaiseErrors(t *testing.T) {
	t.Parallel()
	other := errors.New("disk full")
	for _, tt := range []struct {
		err, want error
	}{
		{alerts.ErrAnomalyAlertOpen, nil},
		{other, other},
	} {
		b, err := alertbridge.New(failingWriter{tt.err}, noResolver{}, nil)
		if err != nil {
			t.Fatalf("New: %v", err)
		}
		_ = b.Start(context.Background())
		if got := b.Raise(context.Background(), fcsDef(t), anomaly.Record{ID: "id"}); !errors.Is(got, tt.want) {
			t.Errorf("Raise with writer error %v = %v, want %v", tt.err, got, tt.want)
		}
	}
}
