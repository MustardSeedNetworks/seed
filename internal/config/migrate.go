package config

// migrate.go moves an on-disk config forward when a persisted key is renamed or
// removed.
//
// Config.UnmarshalJSON rejects unknown fields on purpose: pre-v1, a stale or
// misspelled setting is an error rather than something silently ignored. That
// is right, and it has a consequence nobody had paid for — seed.service is
// Restart=on-failure, so renaming a key turns every existing install into a
// crash-loop the operator cannot fix from the UI, because the daemon never
// starts. Observed on the lab probe when #377's additional_subnets ->
// target_networks rename met a 0.212.11 config.
//
// This is a migration, not a compatibility alias. The old spelling is rewritten
// once and is not accepted afterwards, which is what "migrate every caller in
// the same change" asks for when the caller is a file on disk.
//
// Removal has the same consequence and needed the same treatment. A config
// written by v0.200.0 — a real released version — still carried `pipeline` and
// `server.https`, and the strict decode killed the daemon on both. A removed key
// is stripped and reported, never silently ignored: the operator is told the
// setting is gone and where its replacement lives. An unknown key that is NOT on
// the table is still fatal, so this does not weaken the typo-catching the strict
// decode exists for.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// renamedKey is one persisted key that changed spelling.
type renamedKey struct {
	// introducedIn is the ConfigVersion that first requires the new spelling;
	// a config already at or above it is left alone.
	introducedIn int
	// path is the chain of objects containing the key, outermost first.
	path []string
	from string
	to   string
}

// versionTargetNetworks is the ConfigVersion that renamed
// networkDiscovery.additional_subnets to target_networks (#377).
const versionTargetNetworks = 2

// removedKey is one persisted key the schema no longer has.
//
// Unlike a rename, this is not gated on ConfigVersion. A key the schema does not
// have is never valid at any version, and the version was not always bumped when
// one was dropped — gating on it would leave exactly the configs that need the
// migration unmigrated.
type removedKey struct {
	// path is the chain of objects containing the key, outermost first.
	path []string
	key  string
	// replacement tells the operator where the setting went, or that it is gone.
	// It is the whole value of reporting rather than silently dropping.
	replacement string
	// stripWhen decides, from the value on disk, whether this key can be
	// dropped. nil means always.
	//
	// The distinction it draws is between a key that is merely obsolete and one
	// that carries an instruction the product can no longer honour.
	// `server.https: true` is the former: HTTPS is what Seed does, so the
	// setting is satisfied and dropping it changes nothing. `server.https:
	// false` is the latter — the operator asked for plaintext, and quietly
	// serving TLS while pretending the key was noise would be worse than
	// refusing to start. That one stays fatal, and
	// TestLoadRejectsRemovedTLSServerSettings pins it.
	stripWhen func(value any) bool
}

// String renders the key the way it appears in the file.
func (r removedKey) String() string {
	return strings.Join(append(append([]string{}, r.path...), r.key), ".")
}

// removedKeys is every key the loader strips rather than choking on.
func removedKeys() []removedKey {
	return append(removedDiscoveryKeys(), []removedKey{
		{
			key: "pipeline",
			replacement: "discovery pipeline settings now live under networkDiscovery " +
				"(options, timing) and snmp; re-apply them there",
		},
		{
			path: []string{"interface"},
			key:  "default",
			replacement: "Seed wrote its own choice there as if you had made it; " +
				"select the interface on the page and Seed keeps it",
		},
		{
			path:        []string{"thresholds"},
			key:         "dhcp",
			replacement: "nothing used these limits; the Network card has fixed ones",
		},
		{
			path:        []string{"interface"},
			key:         "ethernet",
			replacement: neverShownInterfaceList,
		},
		{
			path:        []string{"interface"},
			key:         "wifi_list",
			replacement: neverShownInterfaceList,
		},
		{
			path: []string{"dhcp", "rogue_detection"},
			key:  "known_servers",
			replacement: "a known DHCP server can have hardware addresses now; " +
				"enter the servers again under Settings > Network & Discovery",
		},
		{
			key: "ip",
			replacement: "Seed reads the interface's address settings from the system; " +
				"there is nothing to keep",
		},
		{
			key: "link",
			replacement: "Seed never set the interface's speed and duplex; " +
				"set them in the operating system or on the switch port",
		},
		{
			path: []string{"auth"},
			key:  "jwt_secret",
			replacement: "sessions are signed with a key generated at every start and " +
				"end when the daemon restarts; there is nothing to keep",
		},
		{
			path: []string{"auth"},
			key:  "session_timeout",
			replacement: "access tokens last 15 minutes and the refresh cookie " +
				"carries the session; neither is configurable",
		},
		{
			path: []string{"snmp"},
			key:  "communities",
			replacement: "SNMP credentials live in the encrypted device-credential " +
				"vault; add the community there (Settings > Device credentials)",
		},
		{
			path: []string{"snmp"},
			key:  "v3_credentials",
			replacement: "SNMP credentials live in the encrypted device-credential " +
				"vault; add the v3 credential there (Settings > Device credentials)",
		},
		{
			path:        []string{"server"},
			key:         "https",
			replacement: "Seed always serves HTTPS; there is nothing to switch on",
			stripWhen: func(value any) bool {
				enabled, ok := value.(bool)
				return ok && enabled
			},
		},
		// Database tuning the daemon never read (#2570): it always opened with
		// WAL, a 5 s busy timeout and its own pool sizes, the only combination
		// it is tested against.
		{
			path:        []string{"database"},
			key:         "enable_wal",
			replacement: neverReadDatabaseSetting,
		},
		{
			path:        []string{"database"},
			key:         "max_connections",
			replacement: neverReadDatabaseSetting,
		},
		// The fixed google/microsoft/github providers (msn-owner-decisions §33):
		// stripped even when enabled, as there is no issuer or role map to keep.
		{
			path:        []string{"auth"},
			key:         "sso",
			replacement: fixedProvidersRemoved,
			stripWhen:   isFixedProviderSSO,
		},
	}...)
}

// removedDiscoveryKeys is the networkDiscovery part of removedKeys.
func removedDiscoveryKeys() []removedKey {
	return []removedKey{
		// Discovery timers no code ever read (#491). Dropping them changes
		// nothing a running daemon did.
		{
			path:        []string{networkDiscoveryKey},
			key:         "arp_scan_workers",
			replacement: neverReadDiscoveryTimer,
		},
		{
			path:        []string{networkDiscoveryKey},
			key:         "ping_timeout",
			replacement: neverReadDiscoveryTimer,
		},
		{
			path:        []string{networkDiscoveryKey},
			key:         "scan_interval",
			replacement: "the rescan period is networkDiscovery.timing.rescan_interval",
		},
		{
			path:        []string{networkDiscoveryKey, "timing"},
			key:         "probe_interval",
			replacement: neverReadDiscoveryTimer,
		},
		{
			path:        []string{networkDiscoveryKey, "timing"},
			key:         "workers",
			replacement: neverReadDiscoveryTimer,
		},
		{
			path:        []string{networkDiscoveryKey, "options", "portScan"},
			key:         "bannerTimeout",
			replacement: neverReadDiscoveryTimer,
		},
		// Discovery settings the drawer saved and no code read (seed#2926).
		{
			path:        []string{networkDiscoveryKey},
			key:         "auto_scan",
			replacement: "discovery sweeps on startup whenever it is enabled; the link-up scan is fabOptions.autoScanOnLink",
		},
		{
			path:        []string{networkDiscoveryKey},
			key:         "profiler",
			replacement: neverReadDiscoveryTimer,
		},
		{
			path:        []string{networkDiscoveryKey, "options"},
			key:         "tcpProbe",
			replacement: neverReadDiscoveryTimer,
		},
		{
			path:        []string{networkDiscoveryKey, "options", "portScan"},
			key:         "udpPorts",
			replacement: "discovery scans TCP only; nothing replaces the UDP list",
		},
	}
}

// fixedProvidersRemoved is the warning for a config that still lists the
// fixed google/microsoft/github sign-on providers.
const fixedProvidersRemoved = "single sign-on now takes OpenID Connect providers with an issuer " +
	"and a group-to-role map; add them again in Settings > Single sign-on"

// isFixedProviderSSO reports whether an auth.sso value uses the removed
// fixed-provider shape: a provider entry keyed by "name" instead of "id".
func isFixedProviderSSO(value any) bool {
	section, ok := value.(map[string]any)
	if !ok {
		return false
	}
	providers, ok := section["providers"].([]any)
	if !ok {
		return false
	}
	for _, entry := range providers {
		if provider, isObject := entry.(map[string]any); isObject {
			if _, old := provider["name"]; old {
				return true
			}
		}
	}
	return false
}

// neverShownInterfaceList is the report for the two lists of interfaces that were
// watched without anyone being told.
const neverShownInterfaceList = "Seed never showed what it saw there; " +
	"list the interfaces again in Settings > Network Interfaces"

// neverReadDatabaseSetting is the report for a database setting that was
// accepted and saved but never applied.
const neverReadDatabaseSetting = "the database never used this setting; it always runs in WAL mode"

// neverReadDiscoveryTimer is the report for a discovery setting that was
// accepted and saved but never used.
const neverReadDiscoveryTimer = "discovery never used this setting; nothing replaces it"

// networkDiscoveryKey is the config section most removals and renames sit in.
const networkDiscoveryKey = "networkDiscovery"

// renamedKeys is every rename the loader knows how to apply, oldest first.
func renamedKeys() []renamedKey {
	return []renamedKey{
		{
			introducedIn: versionTargetNetworks,
			path:         []string{networkDiscoveryKey},
			from:         "additional_subnets",
			to:           "target_networks",
		},
	}
}

// migrateJSON applies every rename and removal the config is behind, returning
// the rewritten document, the removed keys it stripped, and whether anything
// changed.
//
// It rewrites the operator's own JSON rather than re-marshalling a Config, so a
// five-line config stays five lines instead of gaining every default.
//
// The stripped keys come back rather than being logged here so the migration
// stays a pure function of the document; Load reports them.
func migrateJSON(data []byte) ([]byte, []removedKey, bool, error) {
	var document map[string]any
	// The document may be saved again, so its numbers stay as they are written.
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err := decoder.Decode(&document); err != nil || !json.Valid(data) {
		// Not an object, or not JSON at all. The strict decode that follows
		// will report it far better than this can.
		return data, nil, false, nil //nolint:nilerr // the decoder owns this error
	}

	version := versionOf(document)
	changed := false
	for _, rename := range renamedKeys() {
		if version >= rename.introducedIn {
			continue
		}
		if applyRename(document, rename) {
			changed = true
		}
	}

	var stripped []removedKey
	for _, removed := range removedKeys() {
		if applyRemoval(document, removed) {
			stripped = append(stripped, removed)
			changed = true
		}
	}

	if removed := migrateChecks(document); len(removed) > 0 {
		stripped = append(stripped, removed...)
		changed = true
	}

	if !changed {
		return data, nil, false, nil
	}

	document["version"] = ConfigVersion
	migrated, err := json.MarshalIndent(document, "", "  ")
	if err != nil {
		return nil, nil, false, fmt.Errorf("re-encode migrated config: %w", err)
	}

	return migrated, stripped, true, nil
}

// applyRemoval deletes one key from its containing object, reporting whether it
// was there to delete.
func applyRemoval(document map[string]any, removed removedKey) bool {
	container := document
	for _, segment := range removed.path {
		next, ok := container[segment].(map[string]any)
		if !ok {
			return false
		}
		container = next
	}

	value, present := container[removed.key]
	if !present {
		return false
	}
	if removed.stripWhen != nil && !removed.stripWhen(value) {
		// Left in place on purpose: the strict decode refuses it, and that
		// refusal is the point.
		return false
	}
	delete(container, removed.key)

	return true
}

// versionOf reads the document's version, treating absent or malformed as 0 —
// the same "unversioned" the loader already recognises.
func versionOf(document map[string]any) int {
	raw, ok := document["version"].(json.Number)
	if !ok {
		return 0
	}
	version, err := raw.Float64()
	if err != nil {
		return 0
	}

	return int(version)
}

// applyRename moves one key within its containing object, reporting whether it
// was there to move.
func applyRename(document map[string]any, rename renamedKey) bool {
	container := document
	for _, segment := range rename.path {
		next, ok := container[segment].(map[string]any)
		if !ok {
			return false
		}
		container = next
	}

	value, present := container[rename.from]
	if !present {
		return false
	}
	// A config carrying both spellings keeps the new one; the old is dropped
	// rather than allowed to win by ordering.
	if _, alreadyMigrated := container[rename.to]; !alreadyMigrated {
		container[rename.to] = value
	}
	delete(container, rename.from)

	return true
}
