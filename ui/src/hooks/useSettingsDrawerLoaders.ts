/**
 * useSettingsDrawerLoaders
 *
 * Bundles every per-section fetch callback that SettingsDrawer used to
 * declare inline (thresholds, IP, tests, iperf suggestions, wifi,
 * network-discovery, snmp, link, cable, logs) and the open-time
 * initial-load useEffect that fires them. The drawer passes in the
 * relevant state setters; the hook owns the network
 * calls and the on-open orchestration.
 */

import type { UseActionError } from '@mustardseednetworks/ui-shared/useActionError';
import type React from 'react';
import { useEffect, useState } from 'react';
import { api } from '../api';
import { withIds } from '../components/settings/settingsDrawerNormalizer';
import { useApiActionError } from '../components/ui/ApiActionError';
import { LogComponents, logger } from '../lib/logger';
import type { IperfSuggestion } from '../types/generated/iperf-suggestion';
import type { LogFileResponse } from '../types/generated/log-file-response';
import type { SettingsResponse, ThresholdSettings } from '../types/generated/settings-response';
import type { TestsSettingsResponse } from '../types/generated/tests-settings-response';
import type {
  CableTestSettings as CableTestSettingsType,
  IpSettings,
  NetworkDiscoverySettings,
  SnmpSettings as SnmpSettingsType,
  TestsSettings,
  WiFiSettings as WiFiSettingsType,
} from '../types/settings';

// Loading on open is a background refresh the user did not start; a failed
// section keeps its defaults, and the cause goes to the structured log.
const logLoadFailure = (section: string) => (err: unknown) => {
  logger.error(LogComponents.CONFIG, `Failed to load ${section} on open`, err);
};

const API_BASE: string = import.meta.env.VITE_API_BASE || '';

interface UseSettingsDrawerLoadersArgs {
  isOpen: boolean;
  /** The selected interface: another one has other address settings. */
  currentInterface: string;
  setThresholds: React.Dispatch<React.SetStateAction<ThresholdSettings>>;
  setIpSettings: React.Dispatch<React.SetStateAction<IpSettings>>;
  setDnsInput: (value: string) => void;
  setTestsSettings: (s: TestsSettings) => void;
  setIperfSuggestions: (list: IperfSuggestion[]) => void;
  setIperfSuggestionsStatus: (status: 'idle' | 'loading' | 'error') => void;
  setIperfSuggestionsError: (msg: string | null) => void;
  setWifiSettings: (s: WiFiSettingsType) => void;
  setNetworkDiscoverySettings: (s: NetworkDiscoverySettings) => void;
  setSnmpSettings: (s: SnmpSettingsType) => void;
  setCableTestSettings: (s: CableTestSettingsType) => void;
  setLogPreview: (lines: string[]) => void;
  setLogLoading: (loading: boolean) => void;
  setLogError: (msg: string | null) => void;
  fetchSubnets: () => Promise<void>;
  fetchVulnSettings: () => Promise<void>;
}

interface UseSettingsDrawerLoadersResult {
  fetchIperfSuggestions: () => Promise<void>;
  fetchLogPreview: () => Promise<void>;
  /** Why the address settings could not be loaded, and the way to load them again. */
  ipLoadError: UseActionError['error'];
  reloadIpSettings: () => void;
}

export function useSettingsDrawerLoaders({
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
}: UseSettingsDrawerLoadersArgs): UseSettingsDrawerLoadersResult {
  const fetchThresholds = async (): Promise<void> => {
    await fetch(`${API_BASE}/api/v1/settings`, { credentials: 'include' })
      .then(async (response) => {
        if (response.ok) {
          const data = await (response.json() as Promise<SettingsResponse>);
          setThresholds(data.thresholds);
        }
      })
      .catch((err: unknown) => {
        logger.error(LogComponents.CONFIG, 'Failed to fetch thresholds', err);
      });
  };

  // Taken apart: the object changes with the error, and would load again.
  const { error: ipLoadError, run: runIpLoad } = useApiActionError([currentInterface]);
  const [ipLoads, setIpLoads] = useState(0);

  const fetchIpSettings = async (isCurrent: () => boolean): Promise<void> => {
    const result = await runIpLoad(() =>
      api.get<Partial<IpSettings>>('/api/v1/telemetry/ipconfig/settings'),
    );
    if (!result.ok || !isCurrent()) {
      return;
    }
    const data = result.value;
    setIpSettings({
      interface: data.interface || '',
      mode: data.mode || '',
      address: data.address || '',
      netmask: data.netmask || '24',
      gateway: data.gateway || '',
      dns: data.dns || [],
      staticIsTemporary: data.staticIsTemporary ?? false,
      noDhcp: data.noDhcp,
      noStatic: data.noStatic,
    });
    setDnsInput((data.dns || []).join(', '));
  };

  const fetchTestsSettings = async (): Promise<void> => {
    await fetch(`${API_BASE}/api/v1/telemetry/probes/settings`, { credentials: 'include' })
      .then(async (response) => {
        if (response.ok) {
          const data = await (response.json() as Promise<Partial<TestsSettingsResponse>>);
          setTestsSettings({
            dnsHostname: data.dnsHostname || 'google.com',
            dnsServers: withIds(data.dnsServers || []).map((server) => ({
              ...server,
              enabled: server.enabled !== false,
            })),
            pingTargets: withIds(data.pingTargets || []).map((target) => ({
              ...target,
              enabled: target.enabled !== false,
            })),
            tcpPorts: withIds(data.tcpPorts || []).map((port) => ({
              ...port,
              port: port.port || 80,
              enabled: port.enabled !== false,
            })),
            udpPorts: withIds(data.udpPorts || []).map((port) => ({
              ...port,
              port: port.port || 53,
              enabled: port.enabled !== false,
            })),
            httpEndpoints: withIds(data.httpEndpoints || []).map((endpoint) => ({
              ...endpoint,
              expectedStatus: endpoint.expectedStatus || 200,
              enabled: endpoint.enabled !== false,
            })),
            rtspEndpoints: withIds(data.rtspEndpoints),
            dicomEndpoints: withIds(data.dicomEndpoints),
            hl7Endpoints: withIds(data.hl7Endpoints),
            fhirEndpoints: withIds(data.fhirEndpoints),
            sqlEndpoints: withIds(data.sqlEndpoints),
            fileShareEndpoints: withIds(data.fileShareEndpoints),
            ldapEndpoints: withIds(data.ldapEndpoints),
            ltiEndpoints: withIds(data.ltiEndpoints),
            opcuaEndpoints: withIds(data.opcuaEndpoints),
            modbusEndpoints: withIds(data.modbusEndpoints),
            runPerformance: data.runPerformance ?? true,
            runSpeedtest: data.runSpeedtest ?? true,
            runIperf: data.runIperf ?? true,
            runDiscovery: data.runDiscovery ?? true,
            speedtest: {
              serverId: data.speedtest?.serverId || '',
              autoRunOnLink: data.speedtest?.autoRunOnLink ?? true,
            },
            iperf: {
              autoRunOnLink: data.iperf?.autoRunOnLink ?? true,
            },
          });
        }
      })
      .catch((err: unknown) => {
        logger.error(LogComponents.CONFIG, 'Failed to fetch tests settings', err);
      });
  };

  const fetchIperfSuggestions = async (): Promise<void> => {
    setIperfSuggestionsStatus('loading');
    setIperfSuggestionsError(null);
    await fetch(`${API_BASE}/api/v1/iperf/suggestions`, { credentials: 'include' })
      .then(async (response) => {
        if (response.ok) {
          const data = await (response.json() as Promise<IperfSuggestion[]>);
          setIperfSuggestions(Array.isArray(data) ? data : []);
          setIperfSuggestionsStatus('idle');
        } else {
          setIperfSuggestionsStatus('error');
          setIperfSuggestionsError('No iperf hosts found');
        }
      })
      .catch((err: unknown) => {
        setIperfSuggestionsStatus('error');
        setIperfSuggestionsError(err instanceof Error ? err.message : 'Failed to find iperf hosts');
      });
  };

  const fetchWifiSettings = async (): Promise<void> => {
    await fetch(`${API_BASE}/api/v1/wifi/wifi/settings`, { credentials: 'include' })
      .then(async (response) => {
        if (response.ok) {
          const data = await (response.json() as Promise<Partial<WiFiSettingsType>>);
          setWifiSettings({
            interface: data.interface || '',
            savedInterface: data.interface || '',
            availableWifi: data.availableWifi || [],
            isWireless: data.isWireless ?? false,
          });
        }
      })
      .catch((err: unknown) => {
        logger.error(LogComponents.WIFI, 'Failed to fetch WiFi settings', err);
      });
  };

  const fetchNetworkDiscoverySettings = async (): Promise<void> => {
    await fetch(`${API_BASE}/api/v1/security/devices/settings`, { credentials: 'include' })
      .then(async (response) => {
        if (response.ok) {
          const data = await (response.json() as Promise<Partial<NetworkDiscoverySettings>>);
          setNetworkDiscoverySettings({
            enabled: data.enabled ?? true,
            scanTimeoutMs: data.scanTimeoutMs ?? 30000,
            ipv6Enabled: data.ipv6Enabled ?? true,
            options: data.options ?? {
              passiveProtocols: { lldp: true, cdp: true, edp: true, ndp: true },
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
            timing: data.timing ?? {
              rescanIntervalMs: 60000,
            },
            fingerprinting: data.fingerprinting ?? {
              enabled: false,
              osDetection: false,
              serviceProbes: false,
            },
          });
        }
      })
      .catch((err: unknown) => {
        logger.error(LogComponents.DISCOVERY, 'Failed to fetch network discovery settings', err);
      });
  };

  const fetchSnmpSettings = async (): Promise<void> => {
    await fetch(`${API_BASE}/api/v1/telemetry/snmp/settings`, { credentials: 'include' })
      .then(async (response) => {
        if (response.ok) {
          const data = await (response.json() as Promise<Partial<SnmpSettingsType>>);
          setSnmpSettings({
            timeout: data.timeout ?? 5000,
            retries: data.retries ?? 2,
            port: data.port ?? 161,
          });
        }
      })
      .catch((err: unknown) => {
        logger.error(LogComponents.CONFIG, 'Failed to fetch SNMP settings', err);
      });
  };

  const fetchCableTestSettings = async (): Promise<void> => {
    await fetch(`${API_BASE}/api/v1/settings/cable`, { credentials: 'include' })
      .then(async (response) => {
        if (response.ok) {
          const data = await (response.json() as Promise<Partial<CableTestSettingsType>>);
          setCableTestSettings({
            enabled: data.enabled ?? true,
          });
        }
      })
      .catch((err: unknown) => {
        logger.error(LogComponents.CONFIG, 'Failed to fetch cable test settings', err);
      });
  };

  const fetchLogPreview = async (): Promise<void> => {
    setLogLoading(true);
    setLogError(null);
    await fetch(`${API_BASE}/api/v1/reporting/logs?lines=200`, { credentials: 'include' })
      .then(async (response) => {
        if (!response.ok) {
          throw new Error('Unable to load logs');
        }
        const data = await (response.json() as Promise<LogFileResponse>);
        setLogPreview(data.lines);
      })
      .catch((err: unknown) => {
        setLogPreview([]);
        setLogError(err instanceof Error ? err.message : 'Failed to load log file');
      });
    setLogLoading(false);
  };

  // Load every section each time the drawer opens. The drawer saves only on
  // an edit, so seeding these values never writes them back.
  useEffect(() => {
    if (!isOpen) {
      return;
    }
    fetchThresholds().catch(logLoadFailure('Thresholds'));
    fetchTestsSettings().catch(logLoadFailure('TestsSettings'));
    fetchWifiSettings().catch(logLoadFailure('WifiSettings'));
    fetchNetworkDiscoverySettings().catch(logLoadFailure('NetworkDiscoverySettings'));
    fetchSnmpSettings().catch(logLoadFailure('SnmpSettings'));
    fetchVulnSettings().catch(logLoadFailure('VulnSettings'));
    fetchCableTestSettings().catch(logLoadFailure('CableTestSettings'));
    fetchSubnets().catch(logLoadFailure('Subnets'));
  }, [
    isOpen,
    fetchThresholds,
    fetchTestsSettings,
    fetchWifiSettings,
    fetchNetworkDiscoverySettings,
    fetchSnmpSettings,
    fetchVulnSettings,
    fetchCableTestSettings,
    fetchSubnets,
  ]);

  // The address belongs to one interface, so another selection loads it again.
  // Until then the form belongs to none and cannot be sent.
  useEffect(() => {
    if (!isOpen) {
      return;
    }
    let current = true;
    setIpSettings((prev) => ({ ...prev, interface: '' }));
    fetchIpSettings(() => current).catch(logLoadFailure('IpSettings'));
    return (): void => {
      current = false;
    };
  }, [isOpen, currentInterface, ipLoads, fetchIpSettings, setIpSettings]);

  return {
    fetchIperfSuggestions,
    fetchLogPreview,
    ipLoadError,
    reloadIpSettings: (): void => setIpLoads((n) => n + 1),
  };
}
