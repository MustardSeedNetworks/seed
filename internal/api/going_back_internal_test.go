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
// outside the data directory. Seed 0.311.0 and earlier refuse a file with a field that
// they do not know, readable_from included. testdata has the fields of each. So a field
// that is new since then is written only while somebody uses it.
func TestAnEarlierSeedKnowsEveryFieldInTheSettingsFile(t *testing.T) {
	for _, version := range []string{"0.310.0", "0.311.0"} {
		t.Run(version, func(t *testing.T) {
			list, err := os.ReadFile(filepath.Join("testdata", "settings-fields-"+version+".txt"))
			require.NoError(t, err)
			requireKnownFields(t, strings.Fields(string(list)))
		})
	}
}

func requireKnownFields(t *testing.T, known []string) {
	t.Helper()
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

	putKnownServers(t, s, `[{"address":"192.0.2.1","hardwareAddresses":["02:00:5e:10:00:01"]}]`)
	require.Contains(t, savedFields(t, path), "dhcp.rogue_detection.known.hardware_addresses")
	putKnownServers(t, s, `[]`)
	requireOnly(t, path, known, "after the list of known DHCP servers was emptied")
}

func putKnownServers(t *testing.T, s *Server, list string) {
	t.Helper()
	w := httptest.NewRecorder()
	s.handleRogueDHCPConfig(w, httptest.NewRequest(http.MethodPut, "/api/v1/telemetry/dhcp/rogue/config",
		strings.NewReader(`{"knownServers":`+list+`}`)))
	require.Equal(t, http.StatusOK, w.Code, w.Body)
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
