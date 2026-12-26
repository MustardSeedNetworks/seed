/**
 * settings-sections.fixtures.tsx — one mounting fixture per settings section.
 *
 * Two suites read this table: the role-gate suite (#2467) and the i18n suite
 * (S1-14c). Keeping it in one place is the point — a section added to only one
 * of them is exactly the gap both were written to close.
 */

import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import type { ReactElement } from 'react';
import { SETTINGS_RESPONSE } from '../../../test/settingsResponse';
import type { SettingsResponse } from '../../../types/generated/settings-response';
import {
  DEFAULT_CABLE_TEST_SETTINGS,
  DEFAULT_CARD_SETTINGS,
  DEFAULT_DISPLAY_OPTIONS,
  DEFAULT_IPERF_SETTINGS,
  DEFAULT_NETWORK_DISCOVERY_SETTINGS,
  DEFAULT_SNMP_SETTINGS,
  DEFAULT_TESTS_SETTINGS,
  DEFAULT_THRESHOLDS,
  DEFAULT_VULNERABILITY_SETTINGS,
  type IpSettings,
} from '../../../types/settings';
import { SettingsDrawerNetworkSection } from '../SettingsDrawerNetworkSection';
import { AlertDeliverySettings } from './AlertDeliverySettings';
import { AlertEmailSettings } from './AlertEmailSettings';
import { AlertEscalationSettings } from './AlertEscalationSettings';
import { ApiTokensSettings } from './ApiTokensSettings';
import { AppearanceSettings } from './AppearanceSettings';
import { AuditLogSettings } from './AuditLogSettings';
import { CableTestSettings } from './CableTestSettings';
import { ConfigBackupsSection } from './ConfigBackupsSection';
import { DeviceIdentitySettings } from './DeviceIdentitySettings';
import { DiscoverySettings } from './DiscoverySettings';
import { DnsSettings } from './DnsSettings';
import { GuestNetworkAuditSettings } from './GuestNetworkAuditSettings';
import { HealthChecksSettings } from './HealthChecksSettings';
import { InterfacesSettings } from './InterfacesSettings';
import { LicenseSettings } from './LicenseSettings';
import { LinkSettings } from './LinkSettings';
import { PerformanceSettings } from './PerformanceSettings';
import { RogueDhcpSettings } from './RogueDhcpSettings';
import { SsoSettings } from './SsoSettings';
import { ThresholdsSettings } from './ThresholdsSettings';
import { UsersSettings } from './UsersSettings';
import { VulnerabilitySettings } from './VulnerabilitySettings';
import { WiFiSettings } from './WiFiSettings';

/** A section that is all write controls: one fieldset covers the whole body. */
export interface SectionFixture {
  name: string;
  header: RegExp;
  render: () => ReactElement;
}

/** A section that also carries a read, so it gates per control or per group. */
export interface MixedSectionFixture extends SectionFixture {
  /** The control that reads and must stay usable for a viewer. */
  readControl: RegExp;
  /** Further read-only controls that must survive the gate, by accessible name. */
  alsoUsable?: RegExp[];
}

export const noop = (): void => undefined;
const ipSettings: IpSettings = {
  interface: 'eth0',
  mode: 'dhcp',
  address: '',
  netmask: '',
  gateway: '',
  dns: [],
};

/**
 * Each section's props are its own; the fixture list keeps the assertion
 * identical across all of them, which is the point — one missed section is
 * exactly the defect this covers.
 */
export const SECTIONS: SectionFixture[] = [
  {
    name: 'LinkSettings',
    header: /link/i,
    render: () => <LinkSettings cardSettings={DEFAULT_CARD_SETTINGS} updateCardSettings={noop} />,
  },
  {
    name: 'SettingsDrawerNetworkSection',
    header: /network/i,
    render: () => (
      <SettingsDrawerNetworkSection
        currentInterface="eth0"
        loadError={null}
        onReload={() => undefined}
        ipSettings={ipSettings}
        setIpSettings={noop}
        dnsInput=""
        setDnsInput={noop}
        saveIpSettings={(): Promise<void> => Promise.resolve()}
        savingIp={false}
        movedTo={null}
        ipMessage={null}
        displayOptions={DEFAULT_DISPLAY_OPTIONS}
        setDisplayOptions={noop}
        displayStatus="idle"
        isValidIp={(): boolean => true}
      />
    ),
  },
  {
    name: 'DnsSettings',
    header: /dns/i,
    render: () => (
      <DnsSettings
        testsSettings={DEFAULT_TESTS_SETTINGS}
        setTestsSettings={noop}
        testsStatus="idle"
        cardSettings={DEFAULT_CARD_SETTINGS}
        updateCardSettings={noop}
      />
    ),
  },
  {
    name: 'HealthChecksSettings',
    header: /health/i,
    render: () => (
      <HealthChecksSettings
        testsSettings={DEFAULT_TESTS_SETTINGS}
        setTestsSettings={noop}
        testsStatus="idle"
        cardSettings={DEFAULT_CARD_SETTINGS}
        updateCardSettings={noop}
      />
    ),
  },
  {
    name: 'DeviceIdentitySettings',
    header: /device identity|identidad del equipo/i,
    // The identity is a shared query (the header reads it too), so the
    // section needs a client of its own; a fresh one per render keeps a
    // cached identity from leaking between cases.
    render: () => (
      <QueryClientProvider
        client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}
      >
        <DeviceIdentitySettings />
      </QueryClientProvider>
    ),
  },
  {
    name: 'AppearanceSettings',
    header: /appearance/i,
    render: () => (
      <AppearanceSettings theme="dark" setTheme={noop} unitSystem="sae" setUnitSystem={noop} />
    ),
  },
  {
    name: 'ConfigBackupsSection',
    header: /configuration backups/i,
    render: () => <ConfigBackupsSection />,
  },
  {
    name: 'InterfacesSettings',
    header: /interface/i,
    render: () => (
      <QueryClientProvider client={new QueryClient()}>
        <InterfacesSettings />
      </QueryClientProvider>
    ),
  },
  {
    name: 'ThresholdsSettings',
    header: /thresholds/i,
    render: () => (
      <ThresholdsSettings
        thresholds={DEFAULT_THRESHOLDS}
        setThresholds={noop}
        thresholdsStatus="idle"
      />
    ),
  },
];

export const MIXED_SECTIONS: MixedSectionFixture[] = [
  {
    name: 'CableTestSettings',
    header: /cable test/i,
    readControl: /^refresh$/i,
    render: () => (
      <CableTestSettings
        cableTestSettings={DEFAULT_CABLE_TEST_SETTINGS}
        setCableTestSettings={noop}
        cableTestStatus="idle"
      />
    ),
  },
  {
    name: 'DiscoverySettings',
    header: /^discovery$/i,
    readControl: /^refresh$/i,
    render: () => (
      <QueryClientProvider client={new QueryClient()}>
        <DiscoverySettings
          networkDiscoverySettings={DEFAULT_NETWORK_DISCOVERY_SETTINGS}
          setNetworkDiscoverySettings={noop}
          networkDiscoveryStatus="idle"
          subnets={[]}
          subnetsStatus="idle"
          newSubnetCidr=""
          setNewSubnetCidr={noop}
          newSubnetName=""
          setNewSubnetName={noop}
          subnetError={null}
          setSubnetError={noop}
          addSubnet={noop}
          toggleSubnet={noop}
          deleteSubnet={noop}
          snmpSettings={DEFAULT_SNMP_SETTINGS}
          setSnmpSettings={noop}
          snmpStatus="idle"
          cardSettings={DEFAULT_CARD_SETTINGS}
          updateCardSettings={noop}
        />
      </QueryClientProvider>
    ),
  },
  {
    name: 'PerformanceSettings',
    header: /^performance$/i,
    // A viewer may still scan the LAN for public iperf servers: the button is
    // a read. It sits between the server-address input and the suggestion
    // chips, both writes, which is why this section gates per group.
    readControl: /find iperf hosts/i,
    render: () => (
      <PerformanceSettings
        testsSettings={DEFAULT_TESTS_SETTINGS}
        setTestsSettings={noop}
        iperfSettings={DEFAULT_IPERF_SETTINGS}
        setIperfSettings={noop}
        iperfStatus="idle"
        iperfSuggestions={[{ host: '10.0.0.5', hostname: 'lab-iperf' }]}
        iperfSuggestionsStatus="idle"
        iperfSuggestionsError={null}
        fetchIperfSuggestions={noop}
        cardSettings={DEFAULT_CARD_SETTINGS}
        updateCardSettings={noop}
      />
    ),
  },
  {
    name: 'VulnerabilitySettings',
    header: /vulnerability/i,
    // Two reads: the scanner-status Refresh, and the API-key help toggle that
    // sits directly above the key input. The second is why the NVD group gates
    // per control rather than behind a fieldset.
    readControl: /^refresh$/i,
    alsoUsable: [/requires an api key/i],
    render: () => (
      <VulnerabilitySettings
        settings={DEFAULT_VULNERABILITY_SETTINGS}
        setSettings={noop}
        status="idle"
      />
    ),
  },
];
/**
 * Slice 2 (#2467): the sections that also carry a *read* action.
 *
 * A disabled `<fieldset>` over the whole body would take the read with it —
 * a viewer could no longer refresh the scanner status or the discovery
 * service. These sections gate their write controls only, and the case below
 * asserts both halves at once: the read control stays usable, every write
 * control does not. Asserting only "everything is disabled" is what would let
 * the read regress silently.
 */

/**
 * Three sections read their status banner with the global `fetch` rather than
 * the api client (a GET, so the raw-fetch gate allows it). Without the banner
 * the Refresh button never renders and the read half of the case cannot be
 * asserted at all, so the stub answers each status route with a running one.
 */
export const RAW_GET_BODIES: Record<string, unknown> = {
  '/api/v1/security/discovery/service/status': {
    running: true,
    scanning: false,
    deviceCount: 1,
    sweepCoverage: [],
    neighbourTableUnreadable: false,
    scanLimitMs: 0,
  },
  '/api/v1/config/backups': {
    backups: [{ name: 'b1', createdAt: '2026-09-07T00:00:00Z', size: 1 }],
  },
  '/api/v1/config/version': { current: '1', needsMigration: false },
  // Without a status body the vulnerability banner never renders, and with it
  // the Refresh button that is the read half of that case.
  '/api/v1/security/vulnerabilities/status': { running: false, lastScan: null },
};

/**
 * Sections the role-gate suite covers with a dedicated file of its own, and the
 * i18n suite still has to read. WiFiSettings gates per control (its Forget and
 * Disconnect buttons are writes beside a live scan) and UsersSettings is
 * admin-only, so neither belongs in the two tables above — but a section left
 * out of the copy assertion is exactly the gap S1-14c exists to close. The
 * last three each disable their own writes for a viewer rather than sitting
 * behind a fieldset, so they join here (#2835).
 */
export const COPY_ONLY_SECTIONS: SectionFixture[] = [
  {
    name: 'WiFiSettings',
    header: /wi-?fi/i,
    render: () => (
      <WiFiSettings
        wifiSettings={{
          interface: 'wlan0',
          savedInterface: 'wlan0',
          availableWifi: ['wlan0'],
          isWireless: true,
        }}
        setWifiSettings={noop}
        wifiStatus="idle"
      />
    ),
  },
  { name: 'UsersSettings', header: /users|usuarios/i, render: () => <UsersSettings /> },
  { name: 'SsoSettings', header: /sign-on|sesión único/i, render: () => <SsoSettings /> },
  {
    name: 'AlertDeliverySettings',
    header: /alert delivery/i,
    render: () => <AlertDeliverySettings />,
  },
  {
    name: 'AlertEmailSettings',
    header: /alert email|correo de alertas/i,
    render: () => <AlertEmailSettings />,
  },
  {
    name: 'AlertEscalationSettings',
    header: /alert escalation/i,
    render: () => <AlertEscalationSettings />,
  },
  { name: 'LicenseSettings', header: /^license$/i, render: () => <LicenseSettings /> },
  { name: 'ApiTokensSettings', header: /api tokens/i, render: () => <ApiTokensSettings /> },
  {
    name: 'AuditLogSettings',
    header: /audit log|registro de auditoría/i,
    render: () => (
      <QueryClientProvider client={new QueryClient()}>
        <AuditLogSettings />
      </QueryClientProvider>
    ),
  },
  {
    name: 'GuestNetworkAuditSettings',
    header: /guest network audit/i,
    render: () => <GuestNetworkAuditSettings />,
  },
  {
    name: 'RogueDhcpSettings',
    header: /rogue dhcp|dhcp no autorizados/i,
    render: () => (
      <QueryClientProvider client={new QueryClient()}>
        <RogueDhcpSettings />
      </QueryClientProvider>
    ),
  },
];

/**
 * What the sections above read through the `api` client, so each renders its
 * populated state — a token row, a stored receiver, an audit target — rather
 * than only the empty one, whose copy is a fraction of the section's.
 */
export const API_GET_BODIES: Record<string, unknown> = {
  '/api/v1/interfaces/monitored': {
    interfaces: [
      {
        name: 'eth0',
        wireless: false,
        present: false,
        inUse: false,
        needsLicense: true,
      },
    ],
  },
  '/api/v1/interfaces': { ethernet: [{ name: 'eth1' }], wifi: [] },
  '/api/v1/security/devices/retention': {
    scanDays: 450,
    networkNotKnown: 2,
    networkNotScanned: 1,
    linkLocalNotKnown: 1,
    notAsked: 1,
  },
  '/api/v1/audit': {
    entries: [
      {
        id: 1,
        timestamp: '2026-09-07T00:00:00Z',
        action: 'license.changed',
        after: { tier: 'Pro' },
      },
    ],
    nextBefore: 1,
  },
  '/api/v1/tokens': [
    { id: 'tok-1', name: 'monitoring', prefix: 'sd_pat_ab', createdAt: '2026-09-07T00:00:00Z' },
  ],
  '/api/v1/security/guest-audit/settings': {
    enabled: true,
    targets: [{ ip: '10.0.0.1', label: 'core' }],
    ports: [22, 443],
  },
  '/api/v1/telemetry/dhcp/rogue/config': {
    enabled: true,
    knownServers: [{ address: '192.0.2.1', hardwareAddresses: [] }],
    alertOnDetection: true,
    interface: 'eth0',
  },
  '/api/v1/telemetry/dhcp/rogue': { enabled: true, running: true },
  '/api/v1/telemetry/dhcp/rogue/servers': {
    servers: [
      {
        ip: '192.0.2.66',
        mac: '02:00:5e:00:53:66',
        firstSeen: '2026-12-27T08:00:00Z',
        lastSeen: '2026-12-27T08:05:00Z',
        offerCount: 3,
        isAuthorized: false,
        isShared: false,
      },
    ],
    rogueCount: 1,
    authorizedCount: 0,
  },
  // The escalation section's rule picker reads only each alert's rule.
  '/api/v1/alerts?limit=1000': { count: 1, alerts: [{ rule: 'snmp-interface-down' }] },
  '/api/v1/settings': {
    ...SETTINGS_RESPONSE,
    alerts: {
      syslog: SETTINGS_RESPONSE.alerts.syslog,
      trap: SETTINGS_RESPONSE.alerts.trap,
      webhook: {
        url: 'https://hooks.example.test/seed',
        secretSet: true,
        secretNeedsReentry: false,
      },
      email: {
        host: 'smtp.example.test',
        port: 587,
        tls: 'starttls',
        username: 'seed',
        passwordSet: true,
        passwordNeedsReentry: false,
        from: 'seed@example.test',
        to: ['noc@example.test'],
      },
      escalations: [
        {
          rule: 'snmp-interface-down',
          stages: [
            { afterSeconds: 300, channels: ['webhook'] },
            { afterSeconds: 900, channels: ['webhook', 'email'] },
          ],
          repeatSeconds: 1800,
        },
      ],
    },
    identity: { name: 'seed-idf-3b', location: 'idf-3b-rack-12' },
  } satisfies SettingsResponse,
};
