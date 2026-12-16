package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/anomaly"
	"github.com/MustardSeedNetworks/seed/internal/app"
	dhcpanomaly "github.com/MustardSeedNetworks/seed/internal/dhcp/anomaly"
	snmpanomaly "github.com/MustardSeedNetworks/seed/internal/polling/snmp/anomaly"
)

// anomalyRoute is one device anomaly route: the handler and the source whose
// slice it serves.
type anomalyRoute struct {
	name    string
	source  anomaly.Source
	reader  func(s *Server) *app.SourceAnomalies
	handler func(s *Server) http.HandlerFunc
	path    string
}

func anomalyRoutes() []anomalyRoute {
	return []anomalyRoute{
		{
			name: "snmp", source: anomaly.SourceSNMP, path: "/api/v1/telemetry/snmp/anomalies",
			reader:  func(s *Server) *app.SourceAnomalies { return &s.snmpAnomalies },
			handler: func(s *Server) http.HandlerFunc { return s.handleSNMPAnomalies },
		},
		{
			name: "wired", source: anomaly.SourceWired, path: "/api/v1/telemetry/wired/anomalies",
			reader:  func(s *Server) *app.SourceAnomalies { return &s.wiredAnomalies },
			handler: func(s *Server) http.HandlerFunc { return s.handleWiredAnomalies },
		},
	}
}

// Each route serves its own source's slice only, with the catalog's impact
// re-derived on read, and carries the finding a row leads with.
func TestDeviceAnomalyRoutesServeTheirSourceOnly(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	rec := func(def string, source anomaly.Source, subject anomaly.SubjectRef, finding string) anomaly.Record {
		return anomaly.Record{
			ID: anomaly.RecordID(def, subject), Source: source,
			Anomaly: anomaly.Anomaly{
				DefKey:         def,
				Category:       anomaly.CategoryNetHealth,
				Severity:       anomaly.SeverityWarning,
				Subject:        subject,
				Title:          def,
				Description:    "d",
				Recommendation: "r",
				Evidence:       map[string]string{anomaly.EvidenceFinding: finding},
				FirstSeen:      at,
				LastSeen:       at,
				Count:          1,
			},
		}
	}
	stored := []anomaly.Record{
		rec(snmpanomaly.DefFCSErrors, anomaly.SourceSNMP,
			anomaly.SubjectRef{Kind: anomaly.SubjectInterface, ID: "t1/Gi0/3"},
			"Gi0/3: 120 FCS errors a minute, threshold 10."),
		rec(dhcpanomaly.DefRogueServer, anomaly.SourceWired,
			anomaly.SubjectRef{Kind: anomaly.SubjectInterface, ID: "eth0"},
			"A DHCP server not on the known list offered addresses on eth0: 10.0.0.9."),
		rec("probe-unreachable", anomaly.SourceProbe, anomaly.SubjectRef{Kind: anomaly.SubjectProbe, ID: "p1"}, ""),
	}
	want := map[anomaly.Source]struct{ def, finding string }{
		anomaly.SourceSNMP:  {snmpanomaly.DefFCSErrors, "threshold 10"},
		anomaly.SourceWired: {dhcpanomaly.DefRogueServer, "offered addresses on eth0"},
	}

	for _, route := range anomalyRoutes() {
		t.Run(route.name, func(t *testing.T) {
			t.Parallel()
			db := newTestDB(t)
			cat, err := anomaly.NewCatalog(anomalyDefs()...)
			require.NoError(t, err)
			eng := anomaly.NewEngine(cat)
			s := &Server{}
			s.persist = app.NewPersistence(db)
			*route.reader(s) = app.NewSourceAnomalies(
				route.source,
				s.persistence,
				func() *anomaly.Engine { return eng },
			)
			require.NoError(t, db.Anomalies().Upsert(t.Context(), stored))

			rr := httptest.NewRecorder()
			route.handler(s)(rr, httptest.NewRequest(http.MethodGet, route.path, nil))
			require.Equal(t, http.StatusOK, rr.Code)
			var got WiredAnomaliesResponse
			require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &got))
			require.Equal(t, 1, got.ActiveCount)
			require.Len(t, got.Anomalies, 1)
			a := got.Anomalies[0]
			require.Equal(t, want[route.source].def, a.DefKey)
			require.NotEmpty(t, a.Impact, "impact is re-derived from the catalog")
			require.Contains(t, a.Evidence[anomaly.EvidenceFinding], want[route.source].finding)
		})
	}
}

func TestDeviceAnomalyRoutesWithNoDatabaseAreUnavailable(t *testing.T) {
	t.Parallel()
	for _, route := range anomalyRoutes() {
		t.Run(route.name, func(t *testing.T) {
			t.Parallel()
			s := &Server{}
			*route.reader(s) = app.NewSourceAnomalies(
				route.source,
				s.persistence,
				func() *anomaly.Engine { return nil },
			)
			rr := httptest.NewRecorder()
			route.handler(s)(rr, httptest.NewRequest(http.MethodGet, route.path, nil))
			require.Equal(t, http.StatusServiceUnavailable, rr.Code)
		})
	}
}
