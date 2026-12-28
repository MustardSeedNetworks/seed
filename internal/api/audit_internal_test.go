package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/database"
)

// auditSecret is written into every secret field a case sends. It must never
// appear in the audit log: the before and after values are the masked read
// views, not the request body (seed#3115).
const auditSecret = "audit-sentinel-s3cr3t"

type auditCase struct {
	name       string
	method     string
	path       string
	body       string
	action     string
	kind       string // audit resource_type; empty is settings
	resourceID string
	stepUp     bool
}

func auditCases() []auditCase {
	return []auditCase{
		{
			name: "general settings", method: http.MethodPut, path: "/api/v1/settings",
			body: `{"identity":{"name":"lab-seed","location":"rack 4"},` +
				`"alerts":{"webhook":{"url":"https://hooks.example.test/` + auditSecret + `","secret":"` + auditSecret + `"}}}`,
			action: "config.settings.updated", resourceID: "general",
		},
		{
			name: "snmp transport", method: http.MethodPut, path: "/api/v1/telemetry/snmp/settings",
			body:   `{"timeout":2500,"retries":2,"port":161}`,
			action: "config.snmp.updated", resourceID: "snmp",
		},
		{
			name: "cable test", method: http.MethodPut, path: "/api/v1/settings/cable",
			body:   `{"enabled":true}`,
			action: "config.cable.updated", resourceID: "cable",
		},
		{
			name: "discovery options", method: http.MethodPut, path: "/api/v1/security/discovery/options",
			body:   `{"arpScan":true,"icmpScan":true,"snmpQuery":true,"portScan":{"enabled":true,"preset":"secure"}}`,
			action: "config.discovery.updated", resourceID: "discovery",
		},
		{
			name: "discovery settings", method: http.MethodPut, path: "/api/v1/security/devices/settings",
			body:   `{"enabled":true,"scanTimeoutMs":45000,"ipv6Enabled":true}`,
			action: "config.devices.updated", resourceID: "devices",
		},
		{
			name: "guest audit", method: http.MethodPut, path: "/api/v1/security/guest-audit/settings",
			body:   `{"enabled":true,"targets":[{"ip":"10.1.2.3","label":"EMR"}],"ports":[443]}`,
			action: "config.guest_audit.updated", resourceID: "guest-audit",
		},
		{
			name: "problem thresholds", method: http.MethodPut, path: "/api/v1/security/problems/thresholds",
			body: `{"cpuPercent":70,"memoryPercent":70,"diskPercent":70,"tempCelsius":70,"inputErrorsPerMin":5,` +
				`"outputErrorsPerMin":5,"collisionsPerMin":50,"minSignalDbm":-70,"maxRetryPercent":10,` +
				`"maxChannelUtil":60,"maxCoChannelAps":2}`,
			action: "config.problems.updated", resourceID: "problem-thresholds",
		},
		{
			name: "probe targets", method: http.MethodPut, path: "/api/v1/telemetry/probes/settings",
			body:   `{"dnsHostname":"example.test","pingTargets":[{"name":"gw","host":"192.0.2.1","enabled":true}]}`,
			action: "config.probes.updated", resourceID: "probes",
		},
		{
			name: "rogue dhcp", method: http.MethodPut, path: "/api/v1/telemetry/dhcp/rogue/config",
			body:   `{"enabled":true,"knownServers":[{"address":"192.0.2.53"}],"alertOnDetection":true}`,
			action: "config.rogue_dhcp.updated", resourceID: "rogue-dhcp",
		},
		{
			name: "wifi interface", method: http.MethodPut, path: "/api/v1/wifi/wifi/settings",
			body:   `{"interface":"wlan0"}`,
			action: "config.wifi.updated", resourceID: "wifi",
		},
		{
			name:       "ip configuration",
			method:     http.MethodPut,
			path:       "/api/v1/telemetry/ipconfig/settings",
			body:       `{"interface":"eth0","mode":"static","address":"192.0.2.10","netmask":"255.255.255.0","gateway":"192.0.2.1","dns":["192.0.2.53"]}`,
			action:     "config.ip.updated",
			resourceID: "ip",
			stepUp:     true,
		},
		{
			name: "interface selection", method: http.MethodPut, path: "/api/v1/interface",
			body:   `{"interface":"wlan0"}`,
			action: "config.interface.updated", resourceID: "interface",
		},
		{
			name: "mtu", method: http.MethodPost, path: "/api/v1/network/mtu",
			body:   `{"interface":"eth0","mtu":9000}`,
			action: "config.mtu.updated", resourceID: "mtu", stepUp: true,
		},
		{
			name: "interface approval", method: http.MethodPost, path: "/api/v1/interfaces/approvals",
			body:   `{"name":"{loopback}"}`,
			action: "interface.approved", resourceID: "interface-approvals", stepUp: true,
		},
		{
			name: "vulnerability scanner", method: http.MethodPut, path: "/api/v1/security/vulnerabilities/settings",
			body: `{"enabled":true,"cveDatabase":"nvd","nvdApiKey":"` + auditSecret + `","updateInterval":12,` +
				`"severityThreshold":"high","maxConcurrent":2,"autoScan":true}`,
			action: "config.vulnerabilities.updated", resourceID: "vulnerabilities",
		},
		{
			name: "meraki", method: http.MethodPut, path: "/api/v1/integrations/meraki",
			body:   `{"choice":"on","apiKey":"` + auditSecret + `"}`,
			action: "integrations.meraki.updated", resourceID: "meraki",
		},
		{
			name: "paloalto", method: http.MethodPut, path: "/api/v1/integrations/paloalto",
			body:   `{"choice":"on","endpoint":"https://fw.example.test","apiKey":"` + auditSecret + `"}`,
			action: "integrations.paloalto.updated", resourceID: "paloalto",
		},
		{
			name: "lifecycle feed", method: http.MethodPut, path: "/api/v1/lifecycle/feed",
			body:   `{"choice":"on","clientId":"seed-eox","clientSecret":"` + auditSecret + `"}`,
			action: "lifecycle.feed.updated", resourceID: "lifecycle-feed",
		},
		{
			name: "update mode", method: http.MethodPut, path: "/api/v1/update/settings",
			body:   `{"mode":"off"}`,
			action: "update.settings_changed", resourceID: "update",
		},
		{
			name: "device authorization", method: http.MethodPut,
			path:   "/api/v1/security/devices/02-00-00-00-00-0a/authorization",
			body:   `{"class":"flagged"}`,
			action: "device.authorization.updated", kind: "device", resourceID: "02:00:00:00:00:0A",
		},
		{
			name:   "sso providers",
			method: http.MethodPut,
			path:   "/api/v1/sso/settings",
			body: `{"providers":[{"id":"corp","displayName":"Corp","enabled":true,"issuer":"https://idp.example.test/",` +
				`"clientId":"original-client-id","clientSecret":"` + auditSecret + `",` +
				`"redirectUrl":"https://seed.example.test/api/v1/sso/callback","scopes":["openid"],` +
				`"roleMap":[{"group":"netops","role":"operator"}]}]}`,
			action:     "config.sso.updated",
			resourceID: "sso",
			stepUp:     true,
		},
	}
}

// TestSettingsChangesAreAudited drives each audited change as an admin and
// checks one audit_log row names the action, the admin, the client address,
// both sides of the change, and no secret.
func TestSettingsChangesAreAudited(t *testing.T) {
	for _, tc := range auditCases() {
		t.Run(tc.name, func(t *testing.T) {
			s, db := ssoGateServerWithDB(t)
			s.updates.dir = t.TempDir()
			s.updates.useStarter(&fakeStarter{})
			ApproveInterfacesForTest(t, s, "eth0")
			s.choice.names = adapterNames{}
			sendAuditCase(t, s, tc)
			checkAuditRows(t, db, tc)
		})
	}
}

// An entry shows the host of the webhook's address, and of the mail server's user
// name only that there is one. So it also says when they changed.
func TestHiddenSettingsChangeIsAudited(t *testing.T) {
	s, db := ssoGateServerWithDB(t)
	for _, value := range []string{"first", "second", "second"} {
		sendAuditCase(t, s, auditCase{
			method: http.MethodPut,
			path:   "/api/v1/settings",
			body: `{"alerts":{"webhook":{"url":"https://hooks.example.test/` + value + `","secret":"` + auditSecret + `"},` +
				`"email":{"host":"mail.example.test","username":"` + auditSecret + value + `","password":"` + auditSecret +
				`","from":"seed@example.test","to":["ops@example.test"]}}}`,
		})
	}
	for _, field := range []string{"webhookAddressChanged", "emailUsernameChanged"} {
		var changed, name string
		if err := db.QueryRow(t.Context(), `SELECT group_concat(coalesce(new_value_json ->> ?, 0), ' '),
			max(new_value_json ->> '$.alerts.email.username')
			FROM (SELECT new_value_json FROM audit_log WHERE action = 'config.settings.updated' ORDER BY id)`, "$."+field).
			Scan(&changed, &name); err != nil {
			t.Fatal(err)
		}
		if changed != "1 1 0" || name != "set" {
			t.Errorf("%s = %s with user name %q, want 1 1 0 with set", field, changed, name)
		}
	}
}

func sendAuditCase(t *testing.T, s *Server, tc auditCase) {
	t.Helper()
	body := tc.body
	if strings.Contains(body, "{loopback}") {
		body = strings.ReplaceAll(body, "{loopback}", loopbackName(t))
	}
	req := authedRequest(t, s, tc.method, tc.path, "admin", body)
	if tc.stepUp {
		req = withStepUp(t, s, req)
	}
	req.Header.Set("User-Agent", "audit-test")
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, req)
	if w.Code >= http.StatusBadRequest {
		t.Fatalf("%s %s: %d %s", tc.method, tc.path, w.Code, w.Body.String())
	}
}

func checkAuditRows(t *testing.T, db *database.DB, tc auditCase) {
	t.Helper()
	rows, err := db.Query(t.Context(), `SELECT action, user, resource_type, resource_id,
		old_value_json, new_value_json, ip_address, user_agent FROM audit_log`)
	if err != nil {
		t.Fatalf("read audit log: %v", err)
	}
	defer func() { _ = rows.Close() }()
	wantKind := tc.kind
	if wantKind == "" {
		wantKind = auditResourceSettings
	}
	var matched int
	for rows.Next() {
		var action, user, kind, id, before, after, ip, ua string
		if scanErr := rows.Scan(&action, &user, &kind, &id, &before, &after, &ip, &ua); scanErr != nil {
			t.Fatalf("scan audit row: %v", scanErr)
		}
		if strings.Contains(before+after, auditSecret) {
			t.Errorf("audit row %s carries the secret: before=%s after=%s", action, before, after)
		}
		if action != tc.action {
			continue
		}
		matched++
		if user != "admin" || kind != wantKind || id != tc.resourceID || ip == "" || ua != "audit-test" {
			t.Errorf("audit row = %s by %q on %s/%s from %q (%q)", action, user, kind, id, ip, ua)
		}
		if before == "" || after == "" || before == after {
			t.Errorf("audit row %s before=%s after=%s, want both sides of a change", action, before, after)
		}
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		t.Fatalf("audit rows: %v", rowsErr)
	}
	if matched != 1 {
		t.Errorf("%d audit rows for %s, want 1", matched, tc.action)
	}
}
