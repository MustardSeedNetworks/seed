package api

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/database"
)

// everyHealthCheck returns one endpoint of each kind with every field set.
func everyHealthCheck() config.HealthChecksConfig {
	var hc config.HealthChecksConfig
	lists := reflect.ValueOf(&hc).Elem()
	for _, list := range lists.Fields() {
		if list.Kind() != reflect.Slice {
			continue
		}
		endpoint := reflect.New(list.Type().Elem()).Elem()
		for at, field := range endpoint.Fields() {
			switch field.Kind() {
			case reflect.String:
				field.SetString(at.Name)
			case reflect.Int:
				field.SetInt(7)
			case reflect.Bool:
				field.SetBool(true)
			default:
			}
		}
		list.Set(reflect.Append(list, endpoint))
	}
	return hc
}

// The Tests settings hold no credentials, so a save of what they show must not
// clear them, or the results recorded for the same checks.
func TestSavingTestsKeepsWhatTheyDoNotShow(t *testing.T) {
	s, db := newHealthSettingsServer(t)
	ctx := t.Context()
	want := everyHealthCheck()
	require.NoError(t, s.healthSettings.SeedDefaults(ctx, want))
	before, err := db.Probes().ListProbes(ctx, database.DefaultClientID, "")
	require.NoError(t, err)
	require.Len(t, before, 14)
	for _, p := range before {
		require.NoError(t, db.Probes().RecordResult(ctx, &database.ProbeResult{
			ProbeID: p.ID, Kind: p.Kind, Timestamp: time.Now(), Success: true,
		}))
	}

	shown := httptest.NewRecorder()
	s.handleHealthChecksSettings(shown, httptest.NewRequest(http.MethodGet, "/", http.NoBody))
	require.Equal(t, http.StatusOK, shown.Code)
	require.NotContains(t, shown.Body.String(), "assword")
	saved := httptest.NewRecorder()
	s.handleHealthChecksSettings(saved, httptest.NewRequest(http.MethodPut, "/", shown.Body))
	require.Equal(t, http.StatusOK, saved.Code, saved.Body.String())

	for _, p := range before {
		results, queryErr := db.Probes().QueryResults(ctx, database.ProbeQueryOptions{ProbeID: p.ID})
		require.NoError(t, queryErr)
		require.Len(t, results, 1, "%s results after a save", p.Kind)
	}
	st, err := s.healthSettings.Get(ctx)
	require.NoError(t, err)
	got, expected := reflect.ValueOf(st.Endpoints), reflect.ValueOf(want)
	for at, list := range expected.Fields() {
		if list.Kind() == reflect.Slice {
			require.Equal(t, list.Interface(), got.FieldByIndex(at.Index).Interface(), at.Name)
		}
	}
}
