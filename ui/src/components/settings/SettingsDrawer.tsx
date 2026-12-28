// biome-ignore-all lint/complexity/noExcessiveCognitiveComplexity: Complex component
/**
 * SettingsDrawer Component
 *
 * Purpose: Master settings configuration panel managing all application settings.
 * Renders the sections as SettingsTabs inside a RightDrawer (General, Network &
 * Discovery, Tests, Alert delivery, Account, About) with persistent storage.
 *
 * Key Features:
 * - Multi-section settings: Appearance, Discovery, Network, Performance, Health, DNS, WiFi, SNMP, Thresholds
 * - Persistent storage: Auto-saves settings to server with save status indication
 * - Real-time updates: Changes immediately reflected in UI
 * - Validation: Input validation before saving
 * - Import/Export: Settings backup and restore functionality
 * - Advanced options: Expandable sections for power users
 * - Save status: Shows success/error/unsaved indicators
 * - iperf3 suggestions: Autocomplete for iperf3 server discovery
 * - Keyboard shortcuts: Enter to save, ESC to close
 *
 * Usage:
 * ```typescript
 * <SettingsDrawer isOpen={showSettings} onClose={handleClose} />
 * ```
 *
 * Dependencies: useTheme, useSettings context, all settings section components
 * State: All settings state, save status, validation errors, iperf3 suggestions
 */

import { RightDrawer } from '@mustardseednetworks/ui-shared/RightDrawer';
import { SettingsTabs } from '@mustardseednetworks/ui-shared/SettingsTabs';
import { Bell, Gauge, Info, KeyRound, Network, SlidersHorizontal } from 'lucide-react';
import type React from 'react';
import { useCallback, useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api } from '../../api';
import { useRole } from '../../contexts/RoleContext';
import { useSettings } from '../../contexts/useSettings';
import type { SettingsSection } from '../../hooks/useAppDrawers';
import { useDebouncedAutoSave } from '../../hooks/useDebouncedAutoSave';
import { useExpiringState, useSaveStatus } from '../../hooks/useExpiringState';
import { useSettingsDrawerLoaders } from '../../hooks/useSettingsDrawerLoaders';
import { useSettingsDrawerSavers } from '../../hooks/useSettingsDrawerSavers';
import { useSubnetSettings } from '../../hooks/useSubnetSettings';
import { useTheme } from '../../hooks/useTheme';
import { useVulnerabilitySettings } from '../../hooks/useVulnerabilitySettings';
import type { IperfSuggestion } from '../../types/generated/iperf-suggestion';
import type { ThresholdSettings } from '../../types/generated/settings-response';
import type {
  CableTestSettings as CableTestSettingsType,
  IpSettings,
  NetworkDiscoverySettings,
  SnmpSettings as SnmpSettingsType,
  TestsSettings,
  WiFiSettings as WiFiSettingsType,
} from '../../types/settings';
import { EMPTY_PROTOCOL_ENDPOINTS } from '../../types/settings';
import { ApiActionError, useApiActionError } from '../ui/ApiActionError';
import { RequireAdmin } from '../ui/RequireRole';
import { SettingsDrawerFooter } from './SettingsDrawerFooter';
import { type MovedTo, SettingsDrawerNetworkSection } from './SettingsDrawerNetworkSection';
import { AccountSettings } from './sections/AccountSettings';
import { AlertDeliverySettings } from './sections/AlertDeliverySettings';
import { AlertEmailSettings } from './sections/AlertEmailSettings';
import { AlertEscalationSettings } from './sections/AlertEscalationSettings';
import { ApiTokensSettings } from './sections/ApiTokensSettings';
import { AppearanceSettings } from './sections/AppearanceSettings';
import { AuditLogSettings } from './sections/AuditLogSettings';
import { CableTestSettings } from './sections/CableTestSettings';
import { ConfigBackupsSection } from './sections/ConfigBackupsSection';
import { DeviceIdentitySettings } from './sections/DeviceIdentitySettings';
import { DiscoverySettings } from './sections/DiscoverySettings';
import { DnsSettings } from './sections/DnsSettings';
import { EoxFeedSettings } from './sections/EoxFeedSettings';
import { GuestNetworkAuditSettings } from './sections/GuestNetworkAuditSettings';
import { HealthChecksSettings } from './sections/HealthChecksSettings';
import { InterfacesSettings } from './sections/InterfacesSettings';
import { LicenseSettings } from './sections/LicenseSettings';
import { LinkSettings } from './sections/LinkSettings';
import { PerformanceSettings } from './sections/PerformanceSettings';
import { ProfilesSettings } from './sections/ProfilesSettings';
import { RestartSeedSection } from './sections/RestartSeedSection';
import { RogueDhcpSettings } from './sections/RogueDhcpSettings';
import { SsoSettings } from './sections/SsoSettings';
import { ThresholdsSettings } from './sections/ThresholdsSettings';
import { TrustCertificateSection } from './sections/TrustCertificateSection';
import { UpdateSettings } from './sections/UpdateSettings';
import { UsersSettings } from './sections/UsersSettings';
import { VendorIntegrationSettings } from './sections/VendorIntegrationSettings';
import { VulnerabilitySettings } from './sections/VulnerabilitySettings';
import { WiFiSettings } from './sections/WiFiSettings';
import { INLINE_DEFAULT_CABLE_TEST_SETTINGS } from './settingsDrawerNormalizer';

type SettingsTabId = 'general' | 'network' | 'tests' | 'alerts' | 'account' | 'about';

const TAB_ICON = 'h-4 w-4';

interface SettingsDrawerProps {
  isOpen: boolean;
  onClose: () => void;
  /** The section to open on; without one the drawer keeps the tab it was left on. */
  section?: SettingsSection;
  version?: string;
  /** Whether currently viewing WiFi mode (shows WiFi settings instead of Link/Cable). */
  isWifi?: boolean;
  /** The selected interface: the one that changes of its settings go to. */
  currentInterface: string;
  /** Opens the profile manager from the Profiles section on General. */
  onManageProfiles: () => void;
}

export function SettingsDrawer({
  isOpen,
  onClose,
  section,
  version = 'dev',
  isWifi = false,
  currentInterface,
  onManageProfiles,
}: SettingsDrawerProps): React.ReactElement | null {
  const { t } = useTranslation(['settings', 'errors']);
  const { canWrite } = useRole();
  const { theme, setTheme } = useTheme();
  const [activeTab, setActiveTab] = useState<SettingsTabId>(section ? 'account' : 'general');
  const [tokensRevoked, setTokensRevoked] = useState(0);
  const listTokensAgain = useCallback(() => setTokensRevoked((n) => n + 1), []);
  const [shownSection, setShownSection] = useState(section);
  if (section !== shownSection) {
    setShownSection(section);
    if (section) {
      setActiveTab('account');
    }
  }
  const tabs = [
    { id: 'general', label: t('tabs.general'), icon: <SlidersHorizontal className={TAB_ICON} /> },
    { id: 'network', label: t('tabs.network'), icon: <Network className={TAB_ICON} /> },
    { id: 'tests', label: t('tabs.tests'), icon: <Gauge className={TAB_ICON} /> },
    { id: 'alerts', label: t('tabs.alerts'), icon: <Bell className={TAB_ICON} /> },
    { id: 'account', label: t('tabs.account'), icon: <KeyRound className={TAB_ICON} /> },
    { id: 'about', label: t('tabs.about'), icon: <Info className={TAB_ICON} /> },
  ] as const;

  // Get settings from context - single source of truth
  const {
    displayOptions,
    iperfSettings,
    cardSettings,
    status: settingsStatus,
    updateDisplayOptions,
    updateIperfSettings,
    updateCardSettings,
  } = useSettings();

  // Create setter wrappers that use context update methods
  const setDisplayOptions = (updater: React.SetStateAction<typeof displayOptions>) => {
    const newValue = typeof updater === 'function' ? updater(displayOptions) : updater;
    updateDisplayOptions(newValue);
  };

  const setIperfSettings = (updater: React.SetStateAction<typeof iperfSettings>) => {
    const newValue = typeof updater === 'function' ? updater(iperfSettings) : updater;
    updateIperfSettings(newValue);
  };

  // Track if health check settings were modified - dispatch event on drawer close
  const testsSettingsChangedRef = useRef(false);
  const prevIsOpenRef = useRef(isOpen);

  // When drawer closes, dispatch healthChecksUpdated if test settings changed
  useEffect(() => {
    if (prevIsOpenRef.current && !isOpen && testsSettingsChangedRef.current) {
      // Drawer just closed and test settings were changed
      window.dispatchEvent(new CustomEvent('healthChecksUpdated'));
      testsSettingsChangedRef.current = false;
    }
    prevIsOpenRef.current = isOpen;
  }, [isOpen]);
  const [thresholds, setThresholds] = useState<ThresholdSettings>({
    dns: { good: 50, warning: 100 },
    gateway: { good: 20, warning: 50 },
    wifi: { good: -50, warning: -70 },
    customPing: { good: 50, warning: 100 },
    customTcp: { good: 100, warning: 500 },
    customHttp: { good: 500, warning: 2000 },
    httpTimings: {
      dns: { good: 100, warning: 500 },
      tcp: { good: 100, warning: 500 },
      tls: { good: 150, warning: 500 },
      ttfb: { good: 500, warning: 2000 },
    },
  });
  const [ipSettings, setIpSettings] = useState<IpSettings>({
    interface: '',
    mode: '',
    address: '',
    netmask: '24',
    gateway: '',
    dns: [],
  });
  const [testsSettings, setTestsSettings] = useState<TestsSettings>({
    dnsHostname: 'google.com',
    dnsServers: [],
    pingTargets: [],
    tcpPorts: [],
    udpPorts: [],
    httpEndpoints: [],
    ...EMPTY_PROTOCOL_ENDPOINTS,
    runPerformance: true,
    runSpeedtest: true,
    runIperf: true,
    runDiscovery: true,
    speedtest: {
      serverId: '',
      autoRunOnLink: false,
    },
    iperf: {
      autoRunOnLink: false,
    },
  });

  // FAB Options, Display Options, and iperf Settings now come from SettingsContext above

  const [wifiSettings, setWifiSettings] = useState<WiFiSettingsType>({
    interface: '',
    savedInterface: '',
    availableWifi: [],
    isWireless: false,
  });
  // Link settings (speed/duplex) - #734
  // Cable test settings - #734, #740
  const [cableTestSettings, setCableTestSettings] = useState<CableTestSettingsType>(
    INLINE_DEFAULT_CABLE_TEST_SETTINGS,
  );
  const [dnsInput, setDnsInput] = useState('');
  const [iperfSuggestions, setIperfSuggestions] = useState<IperfSuggestion[]>([]);
  const [iperfSuggestionsStatus, setIperfSuggestionsStatus] = useState<
    'idle' | 'loading' | 'error'
  >('idle');
  const [iperfSuggestionsError, setIperfSuggestionsError] = useState<string | null>(null);
  // Network Discovery settings
  const [networkDiscoverySettings, setNetworkDiscoverySettings] =
    useState<NetworkDiscoverySettings>({
      enabled: true,
      scanTimeoutMs: 0,
      ipv6Enabled: true,
      options: {
        passiveProtocols: {
          lldp: true,
          cdp: true,
          edp: true,
          ndp: true,
        },
        arpScan: true,
        icmpScan: true,
        portScan: {
          enabled: false,
          preset: 'common',
          tcpPorts: '22,80,443,8080-8100',
        },
        traceroute: false,
        snmpQuery: false,
      },
      timing: {
        rescanIntervalMs: 60000,
      },
      fingerprinting: {
        enabled: false,
        osDetection: false,
        serviceProbes: false,
      },
    });
  // SNMP settings
  const [snmpSettings, setSnmpSettings] = useState<SnmpSettingsType>({
    timeout: 5000,
    retries: 2,
    port: 161,
  });
  // Subnet management lives in its own hook
  const {
    subnets,
    newSubnetCidr,
    setNewSubnetCidr,
    newSubnetName,
    setNewSubnetName,
    subnetError,
    setSubnetError,
    subnetsStatus,
    subnetsError,
    fetchSubnets,
    addSubnet,
    toggleSubnet,
    deleteSubnet,
  } = useSubnetSettings();
  // Log preview (debug)
  const [logPreview, setLogPreview] = useState<string[]>([]);
  const [logLoading, setLogLoading] = useState(false);
  const [logError, setLogError] = useState<string | null>(null);
  // Auto-save status for each section
  const [thresholdsStatus, setThresholdsStatus] = useSaveStatus();
  const [testsStatus, setTestsStatus] = useSaveStatus();
  const [wifiStatus, setWifiStatus] = useSaveStatus();
  const [cableTestStatus, setCableTestStatus] = useSaveStatus();
  const [snmpStatus, setSnmpStatus] = useSaveStatus();
  const {
    vulnSettings,
    setVulnSettings,
    vulnStatus,
    vulnError,
    fetchVulnSettings,
    saveVulnSettings,
  } = useVulnerabilitySettings();
  // Status for display, iperf comes from context (settingsStatus)
  const displayStatus = settingsStatus.display;
  const iperfStatus = settingsStatus.iperf;

  const [networkDiscoveryStatus, setNetworkDiscoveryStatus] = useSaveStatus();

  // Legacy state (keep for IP settings which still needs manual apply)
  const [savingIp, setSavingIp] = useState(false);
  // Where Seed is after a change that can cut this very connection: shown until
  // the settings load again, or the server refuses.
  const [movedTo, setMovedTo] = useState<MovedTo | null>(null);
  const [ipMessage, setIpMessage] = useExpiringState<string | null>(null, 3000);

  // Per-section fetch callbacks + open-time orchestration live in their hook
  const { fetchIperfSuggestions, fetchLogPreview, ipLoadError, reloadIpSettings } =
    useSettingsDrawerLoaders({
      isOpen,
      currentInterface,
      setThresholds,
      setIpSettings,
      setDnsInput,
      setTestsSettings,
      setIperfSuggestions,
      setIperfSuggestionsStatus,
      setIperfSuggestionsError,
      setWifiSettings,
      setNetworkDiscoverySettings,
      setSnmpSettings,
      setCableTestSettings,
      setLogPreview,
      setLogLoading,
      setLogError,
      fetchSubnets,
      fetchVulnSettings,
    });

  // Per-section save callbacks live in their own hook
  const {
    saveThresholds,
    saveTestsSettings,
    saveWifiSettings,
    saveCableTestSettings,
    saveNetworkDiscoverySettings,
    saveSnmpSettings,
    errors: saveErrors,
  } = useSettingsDrawerSavers({
    thresholds,
    setThresholdsStatus,
    testsSettings,
    setTestsSettings,
    setTestsStatus,
    testsSettingsChangedRef,
    wifiSettings,
    setWifiSettings,
    setWifiStatus,
    cableTestSettings,
    setCableTestStatus,
    networkDiscoverySettings,
    setNetworkDiscoveryStatus,
    snmpSettings,
    setSnmpStatus,
  });

  const ipAction = useApiActionError([ipSettings, dnsInput]);
  const { interface: loadedFor } = ipSettings;
  useEffect(() => {
    if (loadedFor) {
      setMovedTo(null);
    }
  }, [loadedFor]);

  const saveIpSettings = async (): Promise<void> => {
    setSavingIp(true);
    setIpMessage(null);
    setMovedTo(
      ipSettings.mode === 'static' && ipSettings.seeds
        ? { address: ipSettings.address, canKeep: ipSettings.seeds.canKeep }
        : null,
    );
    let answered = true;
    const dns = dnsInput
      .split(',')
      .map((s) => s.trim())
      .filter((s) => s.length > 0);

    const result = await ipAction.run(() =>
      api
        .put('/api/v1/telemetry/ipconfig/settings', {
          interface: ipSettings.interface,
          mode: ipSettings.mode,
          address: ipSettings.address,
          netmask: ipSettings.netmask,
          gateway: ipSettings.gateway,
          dns,
        })
        .catch((error: unknown) => {
          answered = !(error instanceof TypeError); // fetch got no answer
          throw error;
        }),
    );
    if (result.ok) {
      setIpMessage(t('network.ipSettingsApplied'));
    }
    if (result.ok || !answered) {
      reloadIpSettings();
    } else {
      setMovedTo(null);
    }
    setSavingIp(false);
  };

  // The setters the controls edit through: each edit schedules its group's
  // debounced save, and the loaders keep the raw setters. Every save behind
  // them is minRole: op, so a viewer arms none of them (#2467).
  const editThresholds = useDebouncedAutoSave(setThresholds, saveThresholds, canWrite);
  const editTestsSettings = useDebouncedAutoSave(setTestsSettings, saveTestsSettings, canWrite);
  const editWifiSettings = useDebouncedAutoSave(setWifiSettings, saveWifiSettings, canWrite);
  const editCableTestSettings = useDebouncedAutoSave(
    setCableTestSettings,
    saveCableTestSettings,
    canWrite,
  );
  const editNetworkDiscoverySettings = useDebouncedAutoSave(
    setNetworkDiscoverySettings,
    saveNetworkDiscoverySettings,
    canWrite,
  );
  const editSnmpSettings = useDebouncedAutoSave(setSnmpSettings, saveSnmpSettings, canWrite);
  const editVulnSettings = useDebouncedAutoSave(setVulnSettings, saveVulnSettings, canWrite);

  // Validate IP address format
  const isValidIp = (ip: string): boolean => {
    if (!ip) {
      return true; // Empty is OK for optional fields
    }
    const parts = ip.split('.');
    if (parts.length !== 4) {
      return false;
    }
    return parts.every((p) => {
      const n = Number.parseInt(p, 10);
      return !Number.isNaN(n) && n >= 0 && n <= 255 && p === String(n);
    });
  };

  const renderTab = (): React.ReactElement => {
    switch (activeTab) {
      case 'general':
        return (
          <>
            <DeviceIdentitySettings />

            {/* Appearance Section */}
            <AppearanceSettings
              theme={theme}
              setTheme={setTheme}
              unitSystem={displayOptions.unitSystem || 'sae'}
              setUnitSystem={(unit: 'sae' | 'metric'): void =>
                setDisplayOptions((prev) => ({ ...prev, unitSystem: unit }))
              }
            />

            <ProfilesSettings onManage={onManageProfiles} />

            <ConfigBackupsSection />

            <TrustCertificateSection />
            <RestartSeedSection />
          </>
        );
      case 'network':
        return (
          <>
            <LinkSettings cardSettings={cardSettings} updateCardSettings={updateCardSettings} />

            <CableTestSettings
              cableTestSettings={cableTestSettings}
              setCableTestSettings={editCableTestSettings}
              cableTestStatus={cableTestStatus}
            />

            <ApiActionError error={saveErrors.cable} data-testid="cable-action-error" />

            <SettingsDrawerNetworkSection
              currentInterface={currentInterface}
              loadError={ipLoadError}
              onReload={reloadIpSettings}
              ipSettings={ipSettings}
              setIpSettings={setIpSettings}
              dnsInput={dnsInput}
              setDnsInput={setDnsInput}
              saveIpSettings={saveIpSettings}
              savingIp={savingIp}
              movedTo={movedTo}
              ipMessage={ipMessage}
              displayOptions={displayOptions}
              setDisplayOptions={setDisplayOptions}
              displayStatus={displayStatus}
              isValidIp={isValidIp}
            />

            <ApiActionError error={ipAction.error} data-testid="ip-action-error" />

            {isWifi ? (
              <WiFiSettings
                wifiSettings={wifiSettings}
                setWifiSettings={editWifiSettings}
                wifiStatus={wifiStatus}
              />
            ) : null}
            {isWifi ? (
              <ApiActionError error={saveErrors.wifi} data-testid="wifi-action-error" />
            ) : null}

            <InterfacesSettings />

            <DiscoverySettings
              networkDiscoverySettings={networkDiscoverySettings}
              setNetworkDiscoverySettings={editNetworkDiscoverySettings}
              networkDiscoveryStatus={networkDiscoveryStatus}
              subnets={subnets}
              subnetsStatus={subnetsStatus}
              newSubnetCidr={newSubnetCidr}
              setNewSubnetCidr={setNewSubnetCidr}
              newSubnetName={newSubnetName}
              setNewSubnetName={setNewSubnetName}
              subnetError={subnetError}
              setSubnetError={setSubnetError}
              addSubnet={addSubnet}
              toggleSubnet={toggleSubnet}
              deleteSubnet={deleteSubnet}
              snmpSettings={snmpSettings}
              setSnmpSettings={editSnmpSettings}
              snmpStatus={snmpStatus}
              cardSettings={cardSettings}
              updateCardSettings={updateCardSettings}
            />

            <ApiActionError error={subnetsError} data-testid="subnets-action-error" />
            <ApiActionError
              error={saveErrors.networkDiscovery}
              data-testid="discovery-action-error"
            />
            <ApiActionError error={saveErrors.snmp} data-testid="snmp-action-error" />

            <VulnerabilitySettings
              settings={vulnSettings}
              setSettings={editVulnSettings}
              status={vulnStatus}
            />

            <ApiActionError error={vulnError} data-testid="vulnerability-action-error" />

            {/* Guest-network isolation audit target list (#1004). */}
            <GuestNetworkAuditSettings />
            <RogueDhcpSettings />
          </>
        );
      case 'tests':
        return (
          <>
            <DnsSettings
              testsSettings={testsSettings}
              setTestsSettings={editTestsSettings}
              testsStatus={testsStatus}
              cardSettings={cardSettings}
              updateCardSettings={updateCardSettings}
            />

            <HealthChecksSettings
              testsSettings={testsSettings}
              setTestsSettings={editTestsSettings}
              testsStatus={testsStatus}
              cardSettings={cardSettings}
              updateCardSettings={updateCardSettings}
            />

            <ApiActionError error={saveErrors.tests} data-testid="tests-action-error" />

            <PerformanceSettings
              testsSettings={testsSettings}
              setTestsSettings={editTestsSettings}
              iperfSettings={iperfSettings}
              setIperfSettings={setIperfSettings}
              iperfStatus={iperfStatus}
              iperfSuggestions={iperfSuggestions}
              iperfSuggestionsStatus={iperfSuggestionsStatus}
              iperfSuggestionsError={iperfSuggestionsError}
              fetchIperfSuggestions={fetchIperfSuggestions}
              cardSettings={cardSettings}
              updateCardSettings={updateCardSettings}
            />

            <ThresholdsSettings
              thresholds={thresholds}
              setThresholds={editThresholds}
              thresholdsStatus={thresholdsStatus}
            />

            <ApiActionError error={saveErrors.thresholds} data-testid="settings-action-error" />
          </>
        );
      case 'alerts':
        return (
          <>
            <AlertDeliverySettings />

            <AlertEmailSettings />

            <AlertEscalationSettings />
          </>
        );
      case 'account':
        return (
          <>
            <AccountSettings onTokensRevoked={listTokensAgain} />

            <LicenseSettings />

            {/* The key remounts it: defaultOpen is read once, and the tab may
                already be showing. So may tokens a password change revoked. */}
            <ApiTokensSettings
              key={`${section === 'apiTokens' ? 'open' : 'folded'}-${tokensRevoked}`}
              defaultOpen={section === 'apiTokens'}
            />

            {/* Users CRUD (multi_user, seed#1191) — admin-only section, so an
                operator/viewer never sees user management at all (#1254). The
                in-section buttons stay isAdmin-gated as defense-in-depth. */}
            <RequireAdmin>
              <UsersSettings />
            </RequireAdmin>

            {/* Single sign-on providers and their group-to-role maps — admin-only,
                as GET/PUT /sso/settings are (msn-owner-decisions §33). */}
            <RequireAdmin>
              <SsoSettings />
            </RequireAdmin>

            {/* Opt-in EoX feed (P-D9) — admin-only, as GET/PUT /lifecycle/feed are. */}
            <RequireAdmin>
              <EoxFeedSettings />
            </RequireAdmin>

            {/* Admin-only, as GET /audit is (D-SEED-166). */}
            <RequireAdmin>
              <AuditLogSettings />
            </RequireAdmin>

            {/* Opt-in vendor management APIs (P-D12) — admin-only, as their settings are. */}
            <RequireAdmin>
              <VendorIntegrationSettings />
            </RequireAdmin>
          </>
        );
      case 'about':
        return (
          <>
            {/* Opt-in in-place update (S-U1, ADR-0037): every role reads it,
                only an admin changes it. */}
            <UpdateSettings />
            <SettingsDrawerFooter
              version={version}
              fetchLogPreview={fetchLogPreview}
              logLoading={logLoading}
              logError={logError}
              logPreview={logPreview}
            />
          </>
        );
    }
  };

  if (!isOpen) {
    return null;
  }

  return (
    <RightDrawer
      open={isOpen}
      onClose={onClose}
      title={t('title')}
      closeLabel={t('network.closeSettings')}
      data-testid="settings-drawer"
    >
      <div className="text-sm leading-relaxed">
        <SettingsTabs
          tabs={tabs}
          value={activeTab}
          onChange={(id) => setActiveTab(id as SettingsTabId)}
          label={t('tabs.label')}
        >
          <div className="space-y-4">{renderTab()}</div>
        </SettingsTabs>
      </div>
    </RightDrawer>
  );
}
