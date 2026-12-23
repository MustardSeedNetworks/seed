package config

// migrate_checks.go drops the health check settings Seed stored and never used.
// The probes table is cleaned of the same ones by migration 00054.

import (
	"maps"
	"slices"
	"strings"
)

const nothingUsedIt = "no check used it"

// unusedCheckSettings lists, for each endpoint list, the settings no check reads.
func unusedCheckSettings() map[string][]string {
	return map[string][]string{
		"fhir_endpoints": {"client_id", "client_secret", "token_url"},
		"sql_endpoints":  {"username", "password", "ssl_mode", "test_query"},
		"fileshare_endpoints": {
			"share", "path", "username", "password", "domain",
			"test_read_performance", "test_write_performance", "test_file_size_mb",
		},
		"ldap_endpoints": {"start_tls", "base_dn", "bind_dn", "bind_password", "search_filter"},
		"lti_endpoints": {
			"consumer_key", "consumer_secret", "lti_version", "client_id", "deployment_id", "platform_url",
		},
		"opcua_endpoints": {
			"security_mode", "security_policy", "username", "password", "cert_path", "key_path",
		},
	}
}

// migrateChecks removes the unused settings from every endpoint. It reports each
// kind of setting once, however many endpoints had it.
func migrateChecks(document map[string]any) []removedKey {
	checks, ok := document["healthChecks"].(map[string]any)
	if !ok {
		return nil
	}
	found := map[string]removedKey{}
	for list, keys := range unusedCheckSettings() {
		endpoints, _ := checks[list].([]any)
		for _, entry := range endpoints {
			endpoint, isObject := entry.(map[string]any)
			if !isObject {
				continue
			}
			for _, key := range migrateEndpoint(list, keys, endpoint) {
				removed := removedKey{path: []string{"healthChecks", list}, key: key, replacement: nothingUsedIt}
				found[removed.String()] = removed
			}
		}
	}
	return slices.SortedFunc(maps.Values(found), func(a, b removedKey) int {
		return strings.Compare(a.String(), b.String())
	})
}

// migrateEndpoint changes one endpoint of list and returns the settings it
// removed.
func migrateEndpoint(list string, unused []string, endpoint map[string]any) []string {
	var changed []string
	for _, key := range unused {
		if _, present := endpoint[key]; present {
			delete(endpoint, key)
			changed = append(changed, key)
		}
	}
	driver, _ := endpoint["driver"].(string)
	_, hasDatabase := endpoint["database"]
	if list == "sql_endpoints" && hasDatabase && !strings.EqualFold(driver, "sqlite") {
		delete(endpoint, "database")
		changed = append(changed, "database")
	}
	return changed
}
