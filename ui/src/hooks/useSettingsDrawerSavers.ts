/**
 * useSettingsDrawerSavers
 *
 * Bundles the per-section save callbacks that SettingsDrawer used to
 * declare inline (thresholds, tests, wifi, link, cable, network
 * discovery, snmp). The drawer keeps the state and status setters and
 * passes them in; the hook owns the network calls.
 */

import type { ActionErrorValue } from '@mustardseednetworks/ui-shared/ActionError';
import type React from 'react';
import { api } from '../api';
import { normalizeTestsSettingsForSave } from '../components/settings/settingsDrawerNormalizer';
import { useApiActionError } from '../components/ui/ApiActionError';
import type { ThresholdSettings } from '../types/generated/settings-response';
import type {
  CableTestSettings as CableTestSettingsType,
  LinkSettings as LinkSettingsType,
  NetworkDiscoverySettings,
  SaveStatus,
  SnmpSettings as SnmpSettingsType,
  TestsSettings,
  WiFiSettings as WiFiSettingsType,
} from '../types/settings';

interface UseSettingsDrawerSaversArgs {
  thresholds: ThresholdSettings;
  setThresholdsStatus: (status: SaveStatus) => void;
  testsSettings: TestsSettings;
  setTestsStatus: (status: SaveStatus) => void;
  testsSettingsChangedRef: React.MutableRefObject<boolean>;
  wifiSettings: WiFiSettingsType;
  setWifiStatus: (status: SaveStatus) => void;
  linkSettings: LinkSettingsType;
  setLinkStatus: (status: SaveStatus) => void;
  cableTestSettings: CableTestSettingsType;
  setCableTestStatus: (status: SaveStatus) => void;
  networkDiscoverySettings: NetworkDiscoverySettings;
  setNetworkDiscoveryStatus: (status: SaveStatus) => void;
  snmpSettings: SnmpSettingsType;
  setSnmpStatus: (status: SaveStatus) => void;
}

interface UseSettingsDrawerSaversResult {
  saveThresholds: () => Promise<void>;
  saveTestsSettings: () => Promise<void>;
  saveWifiSettings: () => Promise<void>;
  saveLinkSettings: () => Promise<void>;
  saveCableTestSettings: () => Promise<void>;
  saveNetworkDiscoverySettings: () => Promise<void>;
  saveSnmpSettings: () => Promise<void>;
  /** The failed save's error per section, kept until that section's inputs change. */
  errors: {
    thresholds: ActionErrorValue | null;
    tests: ActionErrorValue | null;
    wifi: ActionErrorValue | null;
    link: ActionErrorValue | null;
    cable: ActionErrorValue | null;
    networkDiscovery: ActionErrorValue | null;
    snmp: ActionErrorValue | null;
  };
}

export function useSettingsDrawerSavers({
  thresholds,
  setThresholdsStatus,
  testsSettings,
  setTestsStatus,
  testsSettingsChangedRef,
  wifiSettings,
  setWifiStatus,
  linkSettings,
  setLinkStatus,
  cableTestSettings,
  setCableTestStatus,
  networkDiscoverySettings,
  setNetworkDiscoveryStatus,
  snmpSettings,
  setSnmpStatus,
}: UseSettingsDrawerSaversArgs): UseSettingsDrawerSaversResult {
  const thresholdsAction = useApiActionError([thresholds]);
  const testsAction = useApiActionError([testsSettings]);
  const wifiAction = useApiActionError([wifiSettings.interface]);
  const linkAction = useApiActionError([linkSettings]);
  const cableAction = useApiActionError([cableTestSettings]);
  const networkDiscoveryAction = useApiActionError([networkDiscoverySettings]);
  const snmpAction = useApiActionError([snmpSettings]);

  const saveThresholds = async (): Promise<void> => {
    setThresholdsStatus('saving');
    const result = await thresholdsAction.run(() => api.put('/api/v1/settings', { thresholds }));
    if (result.ok) {
      setThresholdsStatus('saved');
      setTimeout(() => setThresholdsStatus('idle'), 2000);
    } else {
      setThresholdsStatus('idle');
    }
  };

  const saveTestsSettings = async (): Promise<void> => {
    setTestsStatus('saving');
    const result = await testsAction.run(() =>
      api.put('/api/v1/telemetry/probes/settings', normalizeTestsSettingsForSave(testsSettings)),
    );
    if (result.ok) {
      setTestsStatus('saved');
      setTimeout(() => setTestsStatus('idle'), 2000);
      testsSettingsChangedRef.current = true;
    } else {
      setTestsStatus('idle');
    }
  };

  const saveWifiSettings = async (): Promise<void> => {
    setWifiStatus('saving');
    const result = await wifiAction.run(() =>
      api.put('/api/v1/wifi/wifi/settings', { interface: wifiSettings.interface }),
    );
    if (result.ok) {
      setWifiStatus('saved');
      setTimeout(() => setWifiStatus('idle'), 2000);
    } else {
      setWifiStatus('idle');
    }
  };

  const saveLinkSettings = async (): Promise<void> => {
    setLinkStatus('saving');
    const result = await linkAction.run(() =>
      api.put('/api/v1/settings/link', {
        mode: linkSettings.mode,
        availableModes: linkSettings.availableModes,
      }),
    );
    if (result.ok) {
      setLinkStatus('saved');
      setTimeout(() => setLinkStatus('idle'), 2000);
    } else {
      setLinkStatus('idle');
    }
  };

  const saveCableTestSettings = async (): Promise<void> => {
    setCableTestStatus('saving');
    const result = await cableAction.run(() =>
      api.put('/api/v1/settings/cable', { enabled: cableTestSettings.enabled }),
    );
    if (result.ok) {
      setCableTestStatus('saved');
      setTimeout(() => setCableTestStatus('idle'), 2000);
    } else {
      setCableTestStatus('idle');
    }
  };

  const saveNetworkDiscoverySettings = async (): Promise<void> => {
    setNetworkDiscoveryStatus('saving');
    const result = await networkDiscoveryAction.run(() =>
      api.put('/api/v1/security/devices/settings', networkDiscoverySettings),
    );
    if (result.ok) {
      setNetworkDiscoveryStatus('saved');
      setTimeout(() => setNetworkDiscoveryStatus('idle'), 2000);
    } else {
      setNetworkDiscoveryStatus('idle');
    }
  };

  const saveSnmpSettings = async (): Promise<void> => {
    setSnmpStatus('saving');
    const result = await snmpAction.run(() =>
      api.put('/api/v1/telemetry/snmp/settings', snmpSettings),
    );
    if (result.ok) {
      setSnmpStatus('saved');
      setTimeout(() => setSnmpStatus('idle'), 2000);
    } else {
      setSnmpStatus('idle');
    }
  };

  return {
    saveThresholds,
    saveTestsSettings,
    saveWifiSettings,
    saveLinkSettings,
    saveCableTestSettings,
    saveNetworkDiscoverySettings,
    saveSnmpSettings,
    errors: {
      thresholds: thresholdsAction.error,
      tests: testsAction.error,
      wifi: wifiAction.error,
      link: linkAction.error,
      cable: cableAction.error,
      networkDiscovery: networkDiscoveryAction.error,
      snmp: snmpAction.error,
    },
  };
}
