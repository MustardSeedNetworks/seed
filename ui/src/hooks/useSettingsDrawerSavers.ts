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
  FhirEndpoint,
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
  setTestsSettings: React.Dispatch<React.SetStateAction<TestsSettings>>;
  setTestsStatus: (status: SaveStatus) => void;
  testsSettingsChangedRef: React.MutableRefObject<boolean>;
  wifiSettings: WiFiSettingsType;
  setWifiSettings: React.Dispatch<React.SetStateAction<WiFiSettingsType>>;
  setWifiStatus: (status: SaveStatus) => void;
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
  saveCableTestSettings: () => Promise<void>;
  saveNetworkDiscoverySettings: () => Promise<void>;
  saveSnmpSettings: () => Promise<void>;
  /** The failed save's error per section, kept until that section's inputs change. */
  errors: {
    thresholds: ActionErrorValue | null;
    tests: ActionErrorValue | null;
    wifi: ActionErrorValue | null;
    cable: ActionErrorValue | null;
    networkDiscovery: ActionErrorValue | null;
    snmp: ActionErrorValue | null;
  };
}

type SignInRow = Pick<FhirEndpoint, 'id' | 'credentials' | 'clearCredentials' | 'credentialsSet'>;

/**
 * What was sent about signing in has been done: keep only whether credentials
 * are set. A row edited since the save keeps what the next one will send.
 */
function withoutSent<Row extends SignInRow>(current: Row[], sent: Row[]): Row[] {
  const sentRows = new Map(sent.map((row) => [row.id, row]));
  return current.map((row) => {
    const was = sentRows.get(row.id);
    if (
      was === undefined ||
      (was.credentials === undefined && was.clearCredentials === undefined) ||
      row.credentials !== was.credentials ||
      row.clearCredentials !== was.clearCredentials
    ) {
      return row;
    }
    return {
      ...row,
      credentials: undefined,
      clearCredentials: undefined,
      credentialsSet: row.credentials !== undefined,
    };
  });
}

function dropSentCredentials(current: TestsSettings, sent: TestsSettings): TestsSettings {
  return {
    ...current,
    httpEndpoints: withoutSent(current.httpEndpoints, sent.httpEndpoints),
    fhirEndpoints: withoutSent(current.fhirEndpoints, sent.fhirEndpoints),
    ltiEndpoints: withoutSent(current.ltiEndpoints, sent.ltiEndpoints),
  };
}

export function useSettingsDrawerSavers({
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
}: UseSettingsDrawerSaversArgs): UseSettingsDrawerSaversResult {
  const thresholdsAction = useApiActionError([thresholds]);
  const testsAction = useApiActionError([testsSettings]);
  const wifiAction = useApiActionError([wifiSettings.interface]);
  const cableAction = useApiActionError([cableTestSettings]);
  const networkDiscoveryAction = useApiActionError([networkDiscoverySettings]);
  const snmpAction = useApiActionError([snmpSettings]);

  const saveThresholds = async (): Promise<void> => {
    setThresholdsStatus('saving');
    const result = await thresholdsAction.run(() => api.put('/api/v1/settings', { thresholds }));
    if (result.ok) {
      setThresholdsStatus('saved');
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
      testsSettingsChangedRef.current = true;
      setTestsSettings((current) => dropSentCredentials(current, testsSettings));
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
      setWifiSettings((current) => ({ ...current, savedInterface: wifiSettings.interface }));
    } else {
      setWifiStatus('idle');
    }
  };

  const saveCableTestSettings = async (): Promise<void> => {
    setCableTestStatus('saving');
    const result = await cableAction.run(() =>
      api.put('/api/v1/settings/cable', { enabled: cableTestSettings.enabled }),
    );
    if (result.ok) {
      setCableTestStatus('saved');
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
    } else {
      setSnmpStatus('idle');
    }
  };

  return {
    saveThresholds,
    saveTestsSettings,
    saveWifiSettings,
    saveCableTestSettings,
    saveNetworkDiscoverySettings,
    saveSnmpSettings,
    errors: {
      thresholds: thresholdsAction.error,
      tests: testsAction.error,
      wifi: wifiAction.error,
      cable: cableAction.error,
      networkDiscovery: networkDiscoveryAction.error,
      snmp: snmpAction.error,
    },
  };
}
