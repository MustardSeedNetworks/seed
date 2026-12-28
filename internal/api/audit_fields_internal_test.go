package api

import (
	"encoding"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/app"
)

// auditedViews are the settings that the audit log stores a copy of, by action.
// Each is of the type that recordSettingsAudit takes with that action.
func auditedViews() map[string]any {
	views := map[string]any{}
	addView(views, auditCableUpdated)
	addView(views, auditConfigRestored)
	addView(views, auditDevicesUpdated)
	addView(views, auditDiscoveryUpdated)
	addView(views, auditGuestAuditUpdated)
	addView(views, auditInterfaceApproved)
	addView(views, auditInterfaceUpdated)
	addView(views, auditIPKept)
	addView(views, auditIPReset)
	addView(views, auditIPTrialEnded)
	addView(views, auditIPUpdated)
	addView(views, auditLifecycleFeedUpdated)
	addView(views, auditMerakiUpdated)
	addView(views, auditMonitoredUpdated)
	addView(views, auditMTUUpdated)
	addView(views, auditPaloAltoUpdated)
	addView(views, auditProbesUpdated)
	addView(views, auditProblemsUpdated)
	addView(views, auditRogueDHCPUpdated)
	addView(views, auditSettingsUpdated)
	addView(views, auditSNMPUpdated)
	addView(views, auditSSOUpdated)
	addView(views, auditUpdateSettingsChanged)
	addView(views, auditVulnerabilitiesUpdated)
	addView(views, auditWiFiUpdated)
	return views
}

func addView[T any](views map[string]any, action settingsAction[T]) { views[string(action)] = new(T) }

// plainAuditFields are the fields that the audit log stores as they were entered.
func plainAuditFields() map[string][]string {
	return map[string][]string{
		"config.devices.updated": {
			".options.portScan.preset", ".options.portScan.tcpPorts", ".ouiFilePath",
		},
		"config.discovery.updated": {
			".options.portScan.preset", ".options.portScan.tcpPorts",
		},
		"config.guest_audit.updated": {
			".targets.ip", ".targets.label",
		},
		"config.interface.updated": {
			".activeInterfaces",
			".awaited",
			".awaitedMessage",
			".friendlyName",
			".interface",
			".notApproved",
			".notApprovedHint",
			".type",
			".warning",
			".warningHint",
		},
		"config.interfaces_monitored.updated": {".interfaces"},
		"config.ip.kept":                      {".address", ".interface"},
		"config.ip.reset": {
			".address", ".dns", ".gateway", ".interface", ".mode", ".netmask",
		},
		"config.ip.trial_ended": {
			".address", ".dns", ".gateway", ".interface", ".mode", ".netmask",
		},
		"config.ip.updated": {
			".address", ".dns", ".gateway", ".interface", ".mode", ".netmask",
		},
		"config.probes.updated": {
			".dicomEndpoints.calledAe",
			".dicomEndpoints.callingAe",
			".dicomEndpoints.host",
			".dicomEndpoints.name",
			".dnsHostname",
			".dnsServers.address",
			".fhirEndpoints.authType",
			".fhirEndpoints.baseUrl",
			".fhirEndpoints.name",
			".fileShareEndpoints.host",
			".fileShareEndpoints.name",
			".fileShareEndpoints.protocol",
			".hl7Endpoints.host",
			".hl7Endpoints.name",
			".hl7Endpoints.receivingApp",
			".hl7Endpoints.receivingFacility",
			".hl7Endpoints.sendingApp",
			".hl7Endpoints.sendingFacility",
			".httpEndpoints.authType",
			".httpEndpoints.bodyMatch",
			".httpEndpoints.name",
			".httpEndpoints.url",
			".ldapEndpoints.host",
			".ldapEndpoints.name",
			".ltiEndpoints.authType",
			".ltiEndpoints.launchUrl",
			".ltiEndpoints.name",
			".modbusEndpoints.host",
			".modbusEndpoints.name",
			".modbusEndpoints.registerType",
			".opcuaEndpoints.endpointUrl",
			".opcuaEndpoints.name",
			".pingTargets.host",
			".pingTargets.name",
			".rtspEndpoints.name",
			".rtspEndpoints.url",
			".speedtest.serverId",
			".sqlEndpoints.database",
			".sqlEndpoints.driver",
			".sqlEndpoints.host",
			".sqlEndpoints.name",
			".tcpPorts.host",
			".tcpPorts.name",
			".udpPorts.host",
			".udpPorts.name",
		},
		"config.restored": {
			".changedSections", ".sso.providers.clientId", ".sso.providers.displayName", ".sso.providers.groupsClaim",
			".sso.providers.id", ".sso.providers.issuer", ".sso.providers.redirectUrl", ".sso.providers.roleMap.group",
			".sso.providers.roleMap.role", ".sso.providers.scopes",
		},
		"config.rogue_dhcp.updated": {
			".interface", ".knownServers.address", ".knownServers.hardwareAddresses",
		},
		"config.settings.updated": {
			".alerts.email.from", ".alerts.email.host", ".alerts.email.tls", ".alerts.email.to",
			".alerts.escalations.rule", ".alerts.escalations.stages.channels", ".alerts.syslog.host",
			".alerts.syslog.transport", ".alerts.trap.host", ".displayOptions.unitSystem", ".identity.location",
			".identity.name", ".iperf.direction", ".iperf.protocol", ".iperf.server", ".speedtest.serverId",
		},
		"config.sso.updated": {
			".providers.clientId", ".providers.displayName", ".providers.groupsClaim", ".providers.id",
			".providers.issuer", ".providers.redirectUrl", ".providers.roleMap.group", ".providers.roleMap.role",
			".providers.scopes",
		},
		"config.vulnerabilities.updated": {
			".cveDatabase", ".severityThreshold",
		},
		"config.wifi.updated": {
			".availableWifi", ".interface",
		},
		"config.mtu.updated": {
			".interface",
		},
		"integrations.meraki.updated": {
			".choice", ".endpoint", ".lastError",
		},
		"integrations.paloalto.updated": {
			".choice", ".endpoint", ".lastError",
		},
		"interface.approved": {
			".approved",
		},
		"lifecycle.feed.updated": {
			".choice", ".clientId", ".endpoint", ".lastError", ".tokenUrl",
		},
		"update.settings_changed": {
			".mode", ".source",
		},
	}
}

// fillTexts sets every text in value, and gives each list and map one entry. It
// fails for what it cannot fill, since a secret there would go unnoticed.
func fillTexts(t *testing.T, value reflect.Value, text string) {
	t.Helper()
	if value.Type() == reflect.TypeFor[time.Time]() {
		return
	}
	if _, ownJSON := reflect.TypeAssert[json.Marshaler](value.Addr()); ownJSON {
		t.Fatalf("%s writes its own JSON: say here how to fill it", value.Type())
	}
	if _, ownText := reflect.TypeAssert[encoding.TextMarshaler](value.Addr()); ownText {
		t.Fatalf("%s writes its own text: say here how to fill it", value.Type())
	}
	switch kind := value.Kind(); {
	case kind == reflect.Bool, value.CanInt(), value.CanUint(), value.CanFloat():
	case kind == reflect.String:
		value.SetString(text)
	case kind == reflect.Pointer:
		value.Set(reflect.New(value.Type().Elem()))
		fillTexts(t, value.Elem(), text)
	case kind == reflect.Slice && value.Type().Elem().Kind() != reflect.Uint8:
		value.Set(reflect.MakeSlice(value.Type(), 1, 1))
		fillTexts(t, value.Index(0), text)
	case kind == reflect.Map:
		key, element := reflect.New(value.Type().Key()).Elem(), reflect.New(value.Type().Elem()).Elem()
		fillTexts(t, key, text)
		fillTexts(t, element, text)
		value.Set(reflect.MakeMap(value.Type()))
		value.SetMapIndex(key, element)
	case kind == reflect.Struct:
		for i := range value.NumField() {
			if field := value.Type().Field(i); field.IsExported() && field.Tag.Get("json") != "-" {
				fillTexts(t, value.Field(i), text)
			}
		}
	default:
		t.Fatalf("cannot fill a %s: say here how to", value.Type())
	}
}

// textsWith returns the fields below value whose text holds part.
func textsWith(value any, field, part string) []string {
	var found []string
	switch typed := value.(type) {
	case string:
		if strings.Contains(typed, part) {
			found = append(found, field)
		}
	case []any:
		for _, element := range typed {
			found = append(found, textsWith(element, field, part)...)
		}
	case map[string]any:
		for name, element := range typed {
			if strings.Contains(name, part) {
				found = append(found, field+" (name)")
				name = "*"
			}
			found = append(found, textsWith(element, field+"."+name, part)...)
		}
	}
	return found
}

// TestAuditedFieldsHoldNoSecret puts a secret into every text field of the
// audited settings. In an address, none may hold it. A field that is stored as it
// was entered must be listed in plainAuditFields: when this test fails for a new
// one, decide whether it can hold a secret, and if so, leave it out of the entry
// or have cleanAuditValue in internal/database take it out.
func TestAuditedFieldsHoldNoSecret(t *testing.T) {
	s, db := ssoGateServerWithDB(t)
	stored := func(action string, view any, text string) []string {
		t.Helper()
		fillTexts(t, reflect.ValueOf(view).Elem(), text)
		raw, err := json.Marshal(view)
		if err != nil {
			t.Fatal(err)
		}
		entry := app.AuditRecord{Action: action, Before: json.RawMessage(raw), After: view}
		if err = s.auditLog(t.Context(), entry); err != nil {
			t.Fatal(err)
		}
		var before, after string
		if err = db.QueryRow(t.Context(), `SELECT old_value_json, new_value_json FROM audit_log ORDER BY id DESC LIMIT 1`).
			Scan(&before, &after); err != nil {
			t.Fatal(err)
		}
		if before != after {
			t.Errorf("%s: before %s, after %s", action, before, after)
		}
		var value any
		if err = json.Unmarshal([]byte(after), &value); err != nil {
			t.Fatal(err)
		}
		fields := textsWith(value, "", auditSecret)
		slices.Sort(fields)
		return fields
	}
	for action, view := range auditedViews() {
		for _, format := range []string{
			"https://user:%s@host.example/path", "https://%s@host.example", "https://host.example/path?token=%s",
			"https://host.example/#%s", "user:%s@host.example", "user:%s@host.example:8443", "//user:%s@host.example", "host.example/path?token=%s",
			"host.example#%s", "ask user:%s@host.example first",
			`Get "https://host.example/path?token=%s": EOF`,
		} {
			if fields := stored(action, view, fmt.Sprintf(format, auditSecret)); len(fields) > 0 {
				t.Errorf("%s: %s stored a secret from %q", action, fields, format)
			}
		}
		if fields := stored(action, view, auditSecret); !slices.Equal(fields, plainAuditFields()[action]) {
			t.Errorf("%s stores as entered:\n%q", action, fields)
		}
	}
}

// auditUses is how the package's code records settings changes.
type auditUses struct {
	declared map[string]string // the settingsAction constants, with their values
	recorded []ast.Expr        // the action of each call of recordSettingsAudit
	mentions map[string]int    // how often each name stands in the code
}

func (u *auditUses) add(node ast.Node) bool {
	switch node := node.(type) {
	case *ast.ValueSpec:
		if kind, generic := node.Type.(*ast.IndexExpr); generic && nameOf(kind.X) == "settingsAction" {
			value, _ := node.Values[0].(*ast.BasicLit)
			u.declared[node.Names[0].Name] = strings.Trim(value.Value, `"`)
		}
	case *ast.CallExpr:
		if nameOf(node.Fun) == "recordSettingsAudit" {
			u.recorded = append(u.recorded, node.Args[2])
		}
	case *ast.Ident:
		u.mentions[node.Name]++
	}
	return true
}

func nameOf(node ast.Expr) string {
	if named, isName := node.(*ast.Ident); isName {
		return named.Name
	}
	return ""
}

func findAuditUses(t *testing.T) auditUses {
	t.Helper()
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	uses := auditUses{declared: map[string]string{}, mentions: map[string]int{}}
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		parsed, parseErr := parser.ParseFile(token.NewFileSet(), file, nil, parser.SkipObjectResolution)
		if parseErr != nil {
			t.Fatal(parseErr)
		}
		ast.Inspect(parsed, uses.add)
	}
	return uses
}

// TestEveryAuditedSettingIsListed fails when a settings change is recorded that
// TestAuditedFieldsHoldNoSecret does not check. The compiler sees to the types, so
// this looks for actions that are not constants, or not in auditedViews.
func TestEveryAuditedSettingIsListed(t *testing.T) {
	uses, views := findAuditUses(t), auditedViews()
	if len(uses.declared) != len(views) {
		t.Errorf("auditedViews has %d of the %d actions", len(views), len(uses.declared))
	}
	for name, action := range uses.declared {
		if views[action] == nil {
			t.Errorf("add %s to auditedViews", name)
		}
	}
	for _, action := range uses.recorded {
		// serveIntegrationSettings gets one of the constants from its callers.
		if name := nameOf(action); uses.declared[name] == "" && name != "action" {
			t.Errorf("recordSettingsAudit is given %q, which is no settingsAction constant", name)
		}
	}
	// The other mention of each is its declaration.
	if uses.mentions["recordSettingsAudit"] != len(uses.recorded)+1 {
		t.Error("recordSettingsAudit is used other than by a plain call")
	}
	if uses.mentions["auditResourceSettings"] != 1+1 {
		t.Error("a settings change is recorded without recordSettingsAudit")
	}
}
