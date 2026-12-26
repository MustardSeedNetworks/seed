/**
 * msw handlers for the provider bootstrap Storybook performs on every story.
 *
 * Storybook has no daemon behind it, so these calls used to hit the dev
 * server's HTML fallback and React Query tried to parse `<!doctype` as JSON —
 * 60 error and warning lines in a passing run (#2203). Expected and unexpected
 * failures were indistinguishable, which is how #2201 hid: a real crash in
 * VulnerabilityDetailsModal that was unreachable only because parsing failed
 * before the data existed.
 *
 * Shapes come from the Go handlers, not from guesses:
 *   ProfileListResponse   internal/api/handlers_profiles.go
 *   LicenseStatusResponse internal/api/tokens.go
 *   UserResponse          internal/api/users.go
 * and settings-defaults.json is `config.GetDefaultSettings()` marshalled by
 * the Go type itself, so it cannot drift into a shape the backend never sends.
 */
import type { RecoveryStatus, SetupStatus } from '@mustardseednetworks/auth-ui/firstrun';
import { HttpResponse, http } from 'msw';
import { BONJOUR, NEIGHBOURS } from '../../src/test/cardTableFixtures';
import { HEALTH_CHECK_RESULTS } from '../../src/test/healthCheckResults';
import { historyRange, INTERFACES, interfaceHistory } from '../../src/test/interfaceFixtures';
import { SETTINGS_RESPONSE } from '../../src/test/settingsResponse';
import type { CategorizedInterfacesResponse } from '../../src/types/generated/categorized-interfaces-response';
import type { DeviceCredentialListResponse } from '../../src/types/generated/device-credential-list-response';
import type { DeviceRetentionResponse } from '../../src/types/generated/device-retention-response';
import type { DiscoveryOptionsResponse } from '../../src/types/generated/discovery-options-response';
import type { LifecycleFeedResponse } from '../../src/types/generated/lifecycle-feed-response';
import type { PasskeyEntry } from '../../src/types/generated/passkey-entry';
import type { TelemetryHistoryResponse } from '../../src/types/generated/telemetry-history-response';
import type { VulnFindingsResponse } from '../../src/types/generated/vuln-findings-response';
import type { VulnerabilitySettings } from '../../src/types/generated/vulnerability-settings';
import type { VulnerabilityStatusResponse } from '../../src/types/generated/vulnerability-status-response';
import settingsDefaults from './settings-defaults.json';

/** Matches internal/api/handlers_profiles.go ProfileResponse. */
const defaultProfile = {
  id: 'profile-default',
  name: 'Default',
  description: 'Storybook fixture profile',
  config: {},
  isDefault: true,
  createdAt: '2026-01-01T00:00:00Z',
  updatedAt: '2026-01-01T00:00:00Z',
};

export const handlers = [
  // ProfileListResponse: { profiles, total }
  http.get('*/api/v1/profiles', () => HttpResponse.json({ profiles: [defaultProfile], total: 1 })),
  http.get('*/api/v1/profiles/active', () => HttpResponse.json(defaultProfile)),

  // config.GetDefaultSettings(), marshalled by the Go type.
  http.get('*/api/v1/settings/defaults', () => HttpResponse.json(settingsDefaults)),

  // LicenseStatusResponse. Free is the honest default for a story: it is the
  // unlicensed state, which the backend treats as a valid result rather than
  // an error, and it keeps tier-gated UI in its most restricted form unless a
  // story overrides this handler deliberately.
  http.get('*/api/v1/license', () =>
    HttpResponse.json({
      tier: 'Free',
      tierValue: 0,
      isTrialMode: false,
      canMintTokens: false,
      activated: false,
    }),
  ),

  // SSOProvidersResponse: { providers } — internal/api/sso.go. Empty is the
  // real default: providers only appear once one is configured and enabled.
  http.get('*/api/v1/sso/providers', () => HttpResponse.json({ providers: [] })),

  // Status — internal/api/handlers_setup.go. A fresh install: setup pending,
  // the host command that reads the setup code, and updates on by default.
  http.get('*/api/v1/setup/status', () =>
    HttpResponse.json<SetupStatus>({
      needsSetup: true,
      defaultUsername: 'admin',
      setupCodeStep: {
        file: '/var/lib/seed/setup/setup-code',
        command: 'sudo -u seed cat /var/lib/seed/setup/setup-code',
        shell: 'posix',
      },
      defaultUpdates: 'on',
    }),
  ),

  // LifecycleFeedResponse — internal/api/handlers_lifecycle.go. A fresh install
  // has not answered, which is what the first-run question asks.
  http.get('*/api/v1/lifecycle/feed', () =>
    HttpResponse.json<LifecycleFeedResponse>({
      choice: 'unanswered',
      endpoint: '',
      tokenUrl: '',
      clientId: '',
      hasClientSecret: false,
      fetched: 0,
    }),
  ),

  // CategorizedInterfacesResponse — internal/api/handlers_network.go. A fresh
  // install approves no interface, which is what the first-run step asks about.
  http.get('*/api/v1/interfaces', () =>
    HttpResponse.json<CategorizedInterfacesResponse>({
      currentInterface: 'eth0',
      currentType: 'ethernet',
      ethernet: [
        {
          name: 'eth0',
          type: 'ethernet',
          up: true,
          running: true,
          hardwareAddr: '00:00:5e:00:53:01',
          mtu: 1500,
          addresses: ['192.0.2.10/24'],
          approved: false,
        },
      ],
      wifi: [],
    }),
  ),

  // DiscoverySettings says when a silent device is deleted.
  http.get('*/api/v1/security/devices/retention', () =>
    HttpResponse.json<DeviceRetentionResponse>({
      scanDays: 450,
      networkNotKnown: 12,
      networkNotScanned: 1,
      linkLocalNotKnown: 1,
      notAsked: 3,
    }),
  ),

  // The discovery/vulnerability pair useNetworkDiscoveryAutoScan reads, both
  // with every scan off.
  http.get('*/api/v1/security/discovery/options', () =>
    HttpResponse.json<DiscoveryOptionsResponse>({
      options: {
        passiveProtocols: { lldp: false, cdp: false, edp: false, ndp: false },
        arpScan: false,
        icmpScan: false,
        portScan: { enabled: false, preset: 'common', tcpPorts: '' },
        traceroute: false,
        snmpQuery: false,
      },
    }),
  ),
  http.get('*/api/v1/security/vulnerabilities/settings', () =>
    HttpResponse.json<VulnerabilitySettings>({
      enabled: false,
      cveDatabase: 'nvd',
      nvdApiKey: '',
      updateInterval: 86400,
      severityThreshold: 'medium',
      maxConcurrent: 5,
      autoScan: false,
    }),
  ),

  // VulnerabilitySettings reads the scanner status on mount and logs a failure.
  http.get('*/api/v1/security/vulnerabilities/status', () =>
    HttpResponse.json<VulnerabilityStatusResponse>({
      enabled: false,
      scanning: false,
      severityFilter: 'medium',
      stats: {
        enabled: false,
        running: false,
        devicesScanned: 0,
        totalVulns: 0,
        criticalCount: 0,
        highCount: 0,
        mediumCount: 0,
        lowCount: 0,
        activelyExploited: 0,
        ransomwareRelated: 0,
        lastUpdate: '',
        cveDatabase: 'nvd',
        kevEnabled: false,
      },
    }),
  ),

  // useLogs polls the statistics and logs a failure.
  http.get('*/api/v1/reporting/logs/stats', () =>
    HttpResponse.json({
      totalCount: 0,
      byLevel: {},
      byLayer: {},
      byComponent: {},
      errorsLastHour: 0,
      warningsLastHour: 0,
    }),
  ),

  // The recovery page polls this until a token is outstanding.
  http.get('*/api/v1/recovery/status', () =>
    HttpResponse.json<RecoveryStatus>({
      active: false,
      triggerStep: {
        file: '/var/lib/seed/recovery/recover',
        command: 'sudo -u seed touch /var/lib/seed/recovery/recover',
        shell: 'posix',
      },
    }),
  ),

  // The account card: a local account with one passkey.
  http.get('*/api/v1/auth/step-up/method', () => HttpResponse.json({ method: 'password' })),
  http.get('*/api/v1/auth/webauthn/credentials', () =>
    HttpResponse.json<PasskeyEntry[]>([
      {
        id: 'cGFzc2tleQ',
        name: 'Work laptop',
        createdAt: '2026-01-01T00:00:00Z',
        lastUsedAt: '2026-01-02T00:00:00Z',
      },
    ]),
  ),

  // DeviceVulnerabilities — src/types/vulnerabilities.ts. An empty list is a
  // device that scanned clean, which is a real state rather than an error, and
  // it is the state #2201 could never reach: parsing failed before `data`
  // existed, so `data?.vulnerabilities.length` was never evaluated.
  http.get('*/api/v1/security/vulnerabilities/device', ({ request }) =>
    HttpResponse.json({
      deviceIp: new URL(request.url).searchParams.get('ip') ?? '192.168.1.100',
      mac: '00:11:22:33:44:55',
      hostname: 'storybook-device',
      vendor: 'Storybook',
      product: 'Fixture',
      version: '1.0.0',
      vulnerabilities: [],
      scanTime: '2026-01-01T00:00:00Z',
    }),
  ),

  // VulnFindingsResponse — internal/api/handlers_vuln_triage.go. The device
  // above scanned clean, so it has no persisted finding either.
  http.get('*/api/v1/security/vulnerabilities/findings', () =>
    HttpResponse.json<VulnFindingsResponse>({ count: 0, findings: [] }),
  ),

  // TelemetryHistoryResponse — internal/api/handlers_history.go. A fresh
  // install has sampled nothing yet, so the cards say they are collecting.
  http.get('*/api/v1/history/telemetry', () =>
    HttpResponse.json<TelemetryHistoryResponse>({
      interface: 'en0',
      from: '2026-01-01T00:00:00Z',
      to: '2026-01-02T00:00:00Z',
      points: [],
    }),
  ),

  // The widest-row fixtures the layout stories measure: NeighbourCacheResponse
  // and BrowseResult, internal/api/handlers_neighbours.go and handlers_mdns.go.
  http.get('*/api/v1/network/neighbours', () => HttpResponse.json(NEIGHBOURS)),
  http.get('*/api/v1/discovery/bonjour', () => HttpResponse.json(BONJOUR)),

  // HealthCheckRunResponse, run only when a story clicks Run: the card does not
  // probe on mount.
  http.get('*/api/v1/telemetry/probes/run', () => HttpResponse.json(HEALTH_CHECK_RESULTS)),

  // InterfaceStatsListResponse and InterfaceHistoryResponse, the polled
  // interface list and one interface's rates over a window.
  http.get('*/api/v1/topology/interfaces', () =>
    HttpResponse.json({ interfaces: INTERFACES, count: INTERFACES.length }),
  ),
  http.get('*/api/v1/topology/interfaces/history', ({ request }) =>
    HttpResponse.json(
      interfaceHistory(historyRange(new URL(request.url).searchParams.get('range'))),
    ),
  ),

  // DiscoveryResponse: { devices, status } — src/hooks/useDiscoveredDevices.ts.
  http.get('*/api/v1/security/devices', () =>
    HttpResponse.json({
      devices: [],
      status: { scanning: false, deviceCount: 0, lastScan: '2026-01-01T00:00:00Z' },
    }),
  ),

  // DeviceAuthorizationsResponse — src/hooks/useDeviceAuthorizations.ts. A
  // device nobody has classed is absent, and reads as unknown.
  http.get('*/api/v1/security/devices/authorizations', () =>
    HttpResponse.json({ authorizations: [] }),
  ),

  // DiscoveryServiceStatus — src/types/settings.ts. rescanInterval is a Go
  // time.Duration on the wire, so nanoseconds: 300e9 is five minutes.
  http.get('*/api/v1/security/discovery/service/status', () =>
    HttpResponse.json({
      running: false,
      scanning: false,
      deviceCount: 0,
      lastScan: '2026-01-01T00:00:00Z',
      subnet: '192.168.1.0/24',
      localIP: '192.168.1.10',
      interface: 'eth0',
      activeMethods: [],
      rescanInterval: 300_000_000_000,
    }),
  ),

  // What the PerformanceCard reads on mount: iperf3 absent and no listener.
  // LatestJobResponse — internal/api/handlers_jobs.go. No run on record yet.
  http.get('*/api/v1/jobs/latest', () => HttpResponse.json({ job: null })),
  http.get('*/api/v1/iperf/info', () => HttpResponse.json({ installed: false, version: '' })),
  http.get('*/api/v1/iperf/server/status', () => HttpResponse.json({ running: false })),

  // UpdateStatusResponse — internal/api/update.go, embedding update.UpdateStatus.
  http.get('*/api/v1/updates/status', () =>
    HttpResponse.json({
      state: 'idle',
      progress: 0,
      message: '',
      error: '',
      downloadedBytes: 0,
      totalBytes: 0,
      startedAt: '',
      updateReady: false,
      requiresAction: false,
    }),
  ),

  // UpdateConfigResponse — same file.
  http.get('*/api/v1/updates/config', () =>
    HttpResponse.json({
      enabled: false,
      checkInterval: '24h',
      autoDownload: false,
      autoApply: false,
      includePrerelease: false,
    }),
  ),

  // GET /api/v1/settings answers its own typed shape (SettingsResponse), not
  // the defaults document; the fixture is checked against the generated type.
  http.get('*/api/v1/settings', () => HttpResponse.json(SETTINGS_RESPONSE)),

  // The Wi-Fi settings path really does double the segment; the route is
  // registered as /wifi/wifi/settings in internal/api/server_routes.go, so the
  // client and server agree and this mirrors them rather than correcting one.
  http.get('*/api/v1/wifi/wifi/settings', () =>
    HttpResponse.json({ enabled: false, interface: '', scanIntervalSeconds: 0 }),
  ),
  // WiFiSettings loads the saved networks on mount; its failure is logged as
  // an error, which the console-error gate rightly fails on.
  http.get('*/api/v1/wifi/wifi/saved', () => HttpResponse.json({ networks: [] })),

  // The rest of the settings-drawer loaders. Each is read as a slice of the
  // defaults document, which carries the same keys, so these reuse it rather
  // than inventing a parallel shape that could drift from it.
  http.get('*/api/v1/settings/cable', () => HttpResponse.json(settingsDefaults.cableTest)),
  http.get('*/api/v1/settings/link', () => HttpResponse.json(settingsDefaults.link)),
  http.get('*/api/v1/telemetry/snmp/settings', () => HttpResponse.json(settingsDefaults.snmp)),
  http.get('*/api/v1/telemetry/ipconfig/settings', () => HttpResponse.json({})),
  http.get('*/api/v1/telemetry/probes/settings', () => HttpResponse.json({})),
  http.get('*/api/v1/iperf/suggestions', () => HttpResponse.json({ suggestions: [] })),
  http.get('*/api/v1/security/devices/settings', () =>
    HttpResponse.json(settingsDefaults.networkDiscovery),
  ),
  // guestaudit.Settings. Disabled with no targets is the shipped default and
  // the state GuestNetworkAuditSettings exists to move an operator out of.
  http.get('*/api/v1/security/guest-audit/settings', () =>
    HttpResponse.json({ enabled: false, targets: [] }),
  ),

  // StatusResponse. usePlatformCapabilities reads the capabilities array from
  // here (#749/#750), and without a handler every story that renders a gated
  // surface logged "Failed to read platform capabilities" and failed the
  // console gate.
  //
  // Linux's row set, because that is the platform with nothing degraded — a
  // story should show the feature rather than the "not available here" notice
  // unless it overrides this deliberately.
  http.get('*/api/v1/status', () =>
    HttpResponse.json({
      status: 'ok',
      version: '0.0.0-storybook',
      uptime: 0,
      interface: 'eth0',
      isWireless: false,
      icmpAvailable: true,
      capabilities: [
        { capability: 'interface_listing', title: 'Interface listing', level: 'full' },
        { capability: 'static_ip', title: 'Static IP configuration', level: 'full' },
        { capability: 'dhcp_config', title: 'DHCP configuration', level: 'full' },
        { capability: 'mtu_config', title: 'MTU configuration', level: 'full' },
        { capability: 'link_monitoring', title: 'Link status monitoring', level: 'full' },
        { capability: 'speed_duplex', title: 'Speed/duplex detection', level: 'full' },
        { capability: 'wifi_scanning', title: 'Wi-Fi scanning', level: 'full' },
        { capability: 'wifi_connection', title: 'Wi-Fi connect/disconnect', level: 'full' },
        { capability: 'arp_table', title: 'ARP table reading', level: 'full' },
        { capability: 'ndp_discovery', title: 'IPv6 NDP discovery', level: 'full' },
        { capability: 'bluetooth_scanning', title: 'Bluetooth scanning', level: 'full' },
        { capability: 'gateway_detection', title: 'Gateway detection', level: 'full' },
        { capability: 'dns_detection', title: 'DNS server detection', level: 'full' },
        { capability: 'dhcp_lease_info', title: 'DHCP lease info', level: 'full' },
        { capability: 'vlan_detection', title: 'VLAN detection', level: 'full' },
        { capability: 'vlan_management', title: 'VLAN creation/deletion', level: 'full' },
        {
          capability: 'cable_diagnostics',
          title: 'Cable diagnostics (TDR)',
          level: 'partial',
          note: "Needs a NIC driver that implements ethtool's cable test.",
        },
        { capability: 'phy_info', title: 'PHY layer info', level: 'full' },
        {
          capability: 'optical_monitoring',
          title: 'Digital Optical Monitoring',
          level: 'partial',
          note: 'Needs an SFP/QSFP transceiver that reports diagnostics over ethtool.',
        },
        { capability: 'driver_statistics', title: 'Driver error counters', level: 'full' },
      ],
    }),
  ),

  // The driver counters the card curates (#416).
  http.get('*/api/v1/telemetry/interface/driver-stats', () =>
    HttpResponse.json({
      interface: 'eth0',
      total: 84,
      counters: [
        {
          key: 'rx_crc_errors',
          label: 'CRC errors',
          value: 0,
          meaning:
            'Frames arrived corrupted. Usually cabling, a bad port, or a duplex mismatch — not congestion.',
        },
      ],
    }),
  ),

  http.get('*/api/v1/reporting/logs', () => HttpResponse.json({ logs: [], total: 0 })),
  // AlertEscalationSettings lists recent alerts to offer their rule names.
  http.get('*/api/v1/alerts', () => HttpResponse.json({ count: 0, alerts: [] })),

  // The polling-target form's credential picker lists the vault.
  http.get('*/api/v1/device-credentials', () =>
    HttpResponse.json<DeviceCredentialListResponse>({
      count: 2,
      credentials: [
        {
          id: 'cred-core',
          clientId: 'default',
          name: 'core-switches',
          kind: 'v2c',
          createdAt: '2026-01-01T00:00:00Z',
          updatedAt: '2026-01-01T00:00:00Z',
        },
        {
          id: 'cred-noc',
          clientId: 'default',
          name: 'noc-v3',
          kind: 'v3',
          securityLevel: 'authPriv',
          snmpV3User: 'noc',
          snmpV3AuthProto: 'SHA256',
          snmpV3PrivProto: 'AES',
          createdAt: '2026-01-01T00:00:00Z',
          updatedAt: '2026-01-01T00:00:00Z',
        },
      ],
    }),
  ),

  // useSubnetSettings expects a bare array (it checks Array.isArray and falls
  // back to [] otherwise), not an envelope.
  http.get('*/api/v1/security/devices/subnets', () => HttpResponse.json([])),

  // UserResponse for the current user.
  http.get('*/api/v1/users/me', () =>
    HttpResponse.json({
      id: 1,
      username: 'storybook',
      role: 'admin',
      isActive: true,
      authProvider: 'local',
      createdAt: '2026-01-01T00:00:00Z',
      updatedAt: '2026-01-01T00:00:00Z',
    }),
  ),

  // MfaStatus — internal/api/handlers_mfa.go. Nothing enrolled is the state the
  // card offers both enrolment choices in, which is the one its story renders.
  http.get('*/api/v1/auth/mfa/status', () =>
    HttpResponse.json({ totpEnabled: false, webauthnEnabled: false, webauthnCredentialCount: 0 }),
  ),
];
