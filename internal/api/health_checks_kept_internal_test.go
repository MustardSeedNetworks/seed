package api

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/app"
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
			switch value := field.Addr().Interface().(type) {
			case *string:
				*value = at.Name
			case *int:
				*value = 7
			case *bool:
				*value = true
			case *config.CheckSignIn:
				*value = config.CheckSignIn{AuthType: "basic", Username: "u", Password: "p", BearerToken: "t"}
			}
		}
		list.Set(reflect.Append(list, endpoint))
	}
	hc.SQLEndpoints[0].Driver = "sqlite"
	hc.ModbusEndpoints[0].RegisterType = "coil"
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
	require.NotContains(t, shown.Body.String(), "enc:")
	saved := httptest.NewRecorder()
	s.handleHealthChecksSettings(saved, httptest.NewRequest(http.MethodPut, "/", shown.Body))
	require.Equal(t, http.StatusOK, saved.Code, saved.Body.String())

	for _, p := range before {
		var results int
		require.NoError(
			t,
			db.QueryRow(ctx, "SELECT COUNT(*) FROM probe_results WHERE probe_id = ?", p.ID).Scan(&results),
		)
		require.Equal(t, 1, results, "%s results after a save", p.Kind)
	}
	st, err := s.healthSettings.Get(ctx)
	require.NoError(t, err)
	open := app.NewCheckSecretOpener(s.config)
	for _, signIn := range []*config.CheckSignIn{
		&st.Endpoints.HTTPEndpoints[0].CheckSignIn,
		&st.Endpoints.FHIREndpoints[0].CheckSignIn,
		&st.Endpoints.LTIEndpoints[0].CheckSignIn,
	} {
		for _, sealed := range []*string{&signIn.Username, &signIn.Password, &signIn.BearerToken} {
			require.True(t, config.IsEncrypted(*sealed))
			*sealed, err = open(*sealed)
			require.NoError(t, err)
		}
	}
	got, expected := reflect.ValueOf(st.Endpoints), reflect.ValueOf(want)
	for at, list := range expected.Fields() {
		if list.Kind() == reflect.Slice {
			require.Equal(t, list.Interface(), got.FieldByIndex(at.Index).Interface(), at.Name)
		}
	}
}
