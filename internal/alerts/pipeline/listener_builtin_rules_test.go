package pipeline_test

// The built-in listener rules are alert_rules rows seeded by migration 00049
// (D-SEED-172). These tests run the pipeline over a migrated database, so
// they prove the seeded rows, not a copy of them.

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	alertmodel "github.com/MustardSeedNetworks/seed/internal/alerts"
	"github.com/MustardSeedNetworks/seed/internal/alerts/pipeline"
	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/listener"
)

// seededRules opens a freshly migrated database and returns its alert_rules
// repository, which holds exactly the built-in rows.
func seededRules(t *testing.T) *database.AlertRulesRepository {
	t.Helper()
	db, err := database.Open(filepath.Join(t.TempDir(), "seed.db"))
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db.AlertRules()
}

// scanWith runs one scan of events through a pipeline reading rules from
// repo and returns the alerts it raised.
func scanWith(t *testing.T, repo *database.AlertRulesRepository, events ...*listener.EventRecord) []*alertmodel.Alert {
	t.Helper()
	alerts := &fakeAlerts{}
	p, err := pipeline.NewListenerPipeline(pipeline.ListenerConfig{
		Events: &fakeEvents{rows: events}, Alerts: alerts, Settings: newFakeSettings(),
		Logger: silentLogger(), Now: at, Suppression: time.Minute,
		AlertRules: repo,
	})
	if err != nil {
		t.Fatalf("NewListenerPipeline: %v", err)
	}
	if scanErr := p.ScanOnce(context.Background()); scanErr != nil {
		t.Fatalf("ScanOnce: %v", scanErr)
	}
	return alerts.created
}

// TestSeededBuiltinsMatchTheGoRules pins the seeded rows to the alerts the Go
// built-ins raised before D-SEED-172, field for field.
func TestSeededBuiltinsMatchTheGoRules(t *testing.T) {
	t.Parallel()
	noMessage := syslogEvent("critical", "10.0.0.3:514", at(), "")
	noMessage.PayloadJSON = `{"facility":"3"}`
	tests := []struct {
		name string
		evt  *listener.EventRecord
		want *alertmodel.Alert // nil: no alert
	}{
		{"syslog emergency", syslogEvent("emergency", "10.0.0.1:514", at(), "kernel panic"), &alertmodel.Alert{
			Type: alertmodel.TypeSystem, Severity: alertmodel.SeverityCritical,
			Title: "Syslog emergency from 10.0.0.1:514", Message: "kernel panic",
		}},
		{"syslog alert", syslogEvent("alert", "10.0.0.1:514", at(), "fan failed"), &alertmodel.Alert{
			Type: alertmodel.TypeSystem, Severity: alertmodel.SeverityCritical,
			Title: "Syslog alert from 10.0.0.1:514", Message: "fan failed",
		}},
		{"syslog critical without a message", noMessage, &alertmodel.Alert{
			Type: alertmodel.TypeSystem, Severity: alertmodel.SeverityCritical,
			Title: "Syslog critical from 10.0.0.3:514", Message: "",
		}},
		{"syslog error", syslogEvent("error", "10.0.0.2:514", at(), "SSH login failed"), &alertmodel.Alert{
			Type: alertmodel.TypeSystem, Severity: alertmodel.SeverityError,
			Title: "Syslog error from 10.0.0.2:514", Message: "SSH login failed",
		}},
		{"syslog warning", syslogEvent("warning", "10.0.0.2:514", at(), "disk 80%"), nil},
		{"syslog informational", syslogEvent("informational", "10.0.0.2:514", at(), "cron"), nil},
		{"linkDown trap", trapEvent("1.3.6.1.6.3.1.1.5.3", "10.0.0.5:0", at()), &alertmodel.Alert{
			Type: alertmodel.TypeConnectivity, Severity: alertmodel.SeverityWarning,
			Title: "Link down trap from 10.0.0.5:0", Message: "SNMP linkDown trap received",
		}},
		{"authenticationFailure trap", trapEvent("1.3.6.1.6.3.1.1.5.5", "10.0.0.5:0", at()), &alertmodel.Alert{
			Type: alertmodel.TypeSecurity, Severity: alertmodel.SeverityError,
			Title:   "SNMP authentication failure from 10.0.0.5:0",
			Message: "Repeated authentication failures may indicate a credential probe",
		}},
		{"coldStart trap", trapEvent("1.3.6.1.6.3.1.1.5.1", "10.0.0.5:0", at()), nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := scanWith(t, seededRules(t), tt.evt)
			if tt.want == nil {
				if len(got) != 0 {
					t.Fatalf("raised %d alerts, want none: %+v", len(got), got[0])
				}
				return
			}
			if len(got) != 1 {
				t.Fatalf("raised %d alerts, want 1", len(got))
			}
			a := got[0]
			if a.Type != tt.want.Type || a.Severity != tt.want.Severity ||
				a.Title != tt.want.Title || a.Message != tt.want.Message {
				t.Errorf("alert = %q/%q %q %q, want %q/%q %q %q",
					a.Type, a.Severity, a.Title, a.Message,
					tt.want.Type, tt.want.Severity, tt.want.Title, tt.want.Message)
			}
			if a.Source != tt.evt.SourceAddr || a.Metadata != tt.evt.PayloadJSON {
				t.Errorf("source/metadata = %q/%q, want the event's", a.Source, a.Metadata)
			}
		})
	}
}

// TestAddingARuleKeepsTheBuiltins is the #4156 regression: the first operator
// rule used to switch the built-ins off.
func TestAddingARuleKeepsTheBuiltins(t *testing.T) {
	t.Parallel()
	repo := seededRules(t)
	if err := repo.Create(context.Background(), dbRule("info", "syslog-udp", "informational", "", true)); err != nil {
		t.Fatalf("create: %v", err)
	}
	got := scanWith(t, repo,
		trapEvent("1.3.6.1.6.3.1.1.5.3", "10.0.0.5:0", at()),
		syslogEvent("informational", "10.0.0.1:514", at(), "cron"),
	)
	if len(got) != 2 {
		t.Fatalf("raised %d alerts, want the built-in linkDown and the new rule", len(got))
	}
}
