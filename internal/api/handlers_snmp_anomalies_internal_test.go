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
	snmpanomaly "github.com/MustardSeedNetworks/seed/internal/polling/snmp/anomaly"
)

// The route serves the source=snmp slice only, with the catalog's impact
// re-derived on read, and carries the finding a row leads with.
func TestSNMPAnomaliesServesTheSNMPSourceOnly(t *testing.T) {
	t.Parallel()

	db := newTestDB(t)
	cat, err := anomaly.NewCatalog(anomalyDefs()...)
	require.NoError(t, err)
	eng := anomaly.NewEngine(cat)
	s := &Server{}
	s.persist = app.NewPersistence(db)
	s.snmpAnomalies = app.NewSNMPAnomalies(s.persistence, func() *anomaly.Engine { return eng })

	at := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	rec := func(def string, source anomaly.Source, subject anomaly.SubjectRef) anomaly.Record {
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
				Evidence: map[string]string{
					snmpanomaly.EvidenceFinding: "Gi0/3: 120 FCS errors a minute, threshold 10.",
				},
				FirstSeen: at,
				LastSeen:  at,
				Count:     1,
			},
		}
	}
	require.NoError(t, db.Anomalies().Upsert(t.Context(), []anomaly.Record{
		rec(snmpanomaly.DefFCSErrors, anomaly.SourceSNMP,
			anomaly.SubjectRef{Kind: anomaly.SubjectInterface, ID: "t1/Gi0/3"}),
		rec("probe-unreachable", anomaly.SourceProbe, anomaly.SubjectRef{Kind: anomaly.SubjectProbe, ID: "p1"}),
	}))

	rr := httptest.NewRecorder()
	s.handleSNMPAnomalies(rr, httptest.NewRequest(http.MethodGet, "/api/v1/telemetry/snmp/anomalies", nil))
	require.Equal(t, http.StatusOK, rr.Code)
	var got SNMPAnomaliesResponse
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &got))
	require.Equal(t, 1, got.ActiveCount)
	require.Len(t, got.Anomalies, 1)
	a := got.Anomalies[0]
	require.Equal(t, snmpanomaly.DefFCSErrors, a.DefKey)
	require.NotEmpty(t, a.Impact, "impact is re-derived from the catalog")
	require.Contains(t, a.Evidence[snmpanomaly.EvidenceFinding], "threshold 10")
}

func TestSNMPAnomaliesWithNoDatabaseIsUnavailable(t *testing.T) {
	t.Parallel()
	s := &Server{}
	s.snmpAnomalies = app.NewSNMPAnomalies(s.persistence, func() *anomaly.Engine { return nil })
	rr := httptest.NewRecorder()
	s.handleSNMPAnomalies(rr, httptest.NewRequest(http.MethodGet, "/api/v1/telemetry/snmp/anomalies", nil))
	require.Equal(t, http.StatusServiceUnavailable, rr.Code)
}
