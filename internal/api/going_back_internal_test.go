package api

import (
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// Going back to an earlier version does not bring the settings file back, because it is
// outside the data directory, and Seed 0.310.0 refuses a file with a field that it does
// not know. testdata has the fields of 0.310.0.
func TestSeed0310KnowsEveryFieldInTheSettingsFile(t *testing.T) {
	list, err := os.ReadFile(filepath.Join("testdata", "settings-fields-0.310.0.txt"))
	require.NoError(t, err)
	known := strings.Fields(string(list))

	path := newSettings(t)
	requireOnly(t, path, known, "at the first start")

	s := choiceServer(t, path, nil, "eth0", "eth1")
	save := httptest.NewRecorder()
	s.handleSettings(save, httptest.NewRequest(http.MethodPut, "/api/v1/settings",
		strings.NewReader(`{"thresholds":{"dns":{"warning":61,"critical":162}}}`)))
	require.Equal(t, http.StatusOK, save.Code, save.Body)
	requireOnly(t, path, known, "after a setting was saved")

	require.Equal(t, http.StatusOK, putInterface(t, s, `{"interface":"eth1"}`).Code)
	require.Contains(t, savedFields(t, path), "interface.chosen.name")
	require.Equal(t, http.StatusOK, putInterface(t, s, `{"automatic":true}`).Code)
	requireOnly(t, path, known, "after choosing Automatic")

	require.Equal(t, http.StatusOK, putMonitored(t, s, `{"interfaces":["eth0"]}`).Code)
	require.Contains(t, savedFields(t, path), "interface.monitored.name")
	require.Equal(t, http.StatusOK, putMonitored(t, s, `{"interfaces":[]}`).Code)
	requireOnly(t, path, known, "after the list of watched interfaces was emptied")
}

func requireOnly(t *testing.T, path string, known []string, when string) {
	t.Helper()
	unknown := slices.DeleteFunc(savedFields(t, path), func(name string) bool { return slices.Contains(known, name) })
	require.Empty(t, unknown, when)
}

func savedFields(t *testing.T, path string) []string {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	var doc map[string]any
	require.NoError(t, json.Unmarshal(data, &doc))
	return fieldsIn(doc, "")
}

func fieldsIn(value any, at string) []string {
	var fields []string
	switch value := value.(type) {
	case map[string]any:
		for _, name := range slices.Sorted(maps.Keys(value)) {
			fields = append(fields, at+name)
			fields = append(fields, fieldsIn(value[name], at+name+".")...)
		}
	case []any:
		for _, item := range value {
			fields = append(fields, fieldsIn(item, at)...)
		}
	}
	return fields
}
