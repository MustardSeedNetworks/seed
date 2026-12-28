// biome-ignore-all lint/complexity/noExcessiveCognitiveComplexity: Coordinates port-scan and vuln-scan automation; mirrors structure of original NetworkDiscoveryCard inline code
/**
 * useNetworkDiscoveryAutoScan
 *
 * Hosts the port-scan + vulnerability-scan automation that previously
 * lived inline in NetworkDiscoveryCard. The hook:
 * - fetches the discovery options + vulnerability settings on mount
 * - exposes a manual deep-scan callback used by the discovery modal
 * - watches incoming devices and auto-runs port scans (up to 3 concurrent)
 * - watches devices with useful fingerprint info and auto-triggers vuln scans
 *
 * Returns just the deep-scan callback the parent needs to wire into the
 * full-screen DiscoveryModal; everything else is internal state plus
 * tracked-set refs to prevent double-scanning the same device.
 */

import { toApiError } from '@mustardseednetworks/auth-ui/errors';
import type { ActionErrorValue } from '@mustardseednetworks/ui-shared/ActionError';
import { useEffect, useRef, useState } from 'react';
import { api } from '../api';
import { COMMON_PORTS } from '../components/cards/NetworkDiscoveryCardHelpers';
import type {
  DeepScanResult,
  DiscoveredDevice,
  DiscoverySettingsForAutoScan,
  NetworkDiscoveryData,
  PortScanResult,
} from '../components/cards/networkDiscoveryCardTypes';
import { useRole } from '../contexts/RoleContext';
import { submitJob } from '../lib/jobsClient';
import { LogComponents, logger } from '../lib/logger';
import type { DiscoveryOptionsResponse } from '../types/generated/discovery-options-response';
import type { PortScanRequest } from '../types/generated/port-scan-request';
import type { PortScanResponse, ServiceInfo } from '../types/generated/port-scan-response';
import type { VulnScanRequest } from '../types/generated/vuln-scan-request';
import type { VulnerabilitySettings } from '../types/generated/vulnerability-settings';

const MAX_CONCURRENT_SCANS = 3;

interface UseNetworkDiscoveryAutoScanResult {
  /** Operator-started port scan of one device (the discovery modal's button). */
  handleDeepScan: (ip: string) => Promise<void>;
  /** Why the last operator-started port scan failed; null once a new one starts. */
  deepScanError: ActionErrorValue | null;
}

export function useNetworkDiscoveryAutoScan(
  data: NetworkDiscoveryData | null,
): UseNetworkDiscoveryAutoScanResult {
  const { canWrite } = useRole();
  const [deepScanError, setDeepScanError] = useState<ActionErrorValue | null>(null);
  const [scanningDevices, setScanningDevices] = useState<Set<string>>(new Set());
  const [_scanResults, setScanResults] = useState<Map<string, DeepScanResult>>(new Map());
  const [autoScanSettings, setAutoScanSettings] = useState<DiscoverySettingsForAutoScan>({
    portScanEnabled: false,
    vulnScanEnabled: false,
    vulnAutoScan: false,
  });

  // Fetch settings for auto-scan behavior on mount. Its scans take the operator
  // role, so without it they stay off.
  useEffect(() => {
    if (!canWrite) {
      return;
    }
    const fetchSettings = async (): Promise<void> => {
      const apiBase = import.meta.env.VITE_API_BASE || '';
      try {
        const discoveryResponse = await fetch(`${apiBase}/api/v1/security/discovery/options`, {
          credentials: 'include',
        });
        if (discoveryResponse.ok) {
          const discoveryData = (await discoveryResponse.json()) as DiscoveryOptionsResponse;
          const portScanEnabled = discoveryData.options.portScan.enabled;

          const vulnResponse = await fetch(`${apiBase}/api/v1/security/vulnerabilities/settings`, {
            credentials: 'include',
          });
          let vulnEnabled = false;
          let vulnAutoScan = false;
          if (vulnResponse.ok) {
            const vulnData = (await vulnResponse.json()) as VulnerabilitySettings;
            vulnEnabled = vulnData.enabled;
            vulnAutoScan = vulnData.autoScan;
          }

          setAutoScanSettings({
            portScanEnabled,
            vulnScanEnabled: vulnEnabled,
            vulnAutoScan,
          });
        }
      } catch (error) {
        logger.debug(LogComponents.DISCOVERY, 'Failed to fetch auto-scan settings', {
          error: error instanceof Error ? error.message : String(error),
        });
      }
    };

    fetchSettings().catch((error: unknown) => {
      logger.error(LogComponents.DISCOVERY, 'Auto-scan settings fetch failed', error);
    });
  }, [canWrite]);

  // Trigger vulnerability scan for a device based on any good info we have
  const triggerVulnScan = async (
    ip: string,
    device?: DiscoveredDevice,
    services?: ServiceInfo[],
  ) => {
    if (!(autoScanSettings.vulnScanEnabled && autoScanSettings.vulnAutoScan)) {
      return;
    }

    let hasGoodInfo = false;
    const reasons: string[] = [];

    // Check port scan services
    if (services && services.length > 0) {
      const openServices = services.filter(
        (s) => s.state === 'open' && (s.banner || s.version || s.service !== 'unknown'),
      );
      if (openServices.length > 0) {
        hasGoodInfo = true;
        reasons.push(`${openServices.length} services`);
      }
    }

    // Check device info if provided
    if (device) {
      if (device.osGuess) {
        hasGoodInfo = true;
        reasons.push('OS guess');
      }
      if (device.lldpInfo?.systemDescription) {
        hasGoodInfo = true;
        reasons.push('LLDP system info');
      }
      if (device.cdpInfo?.platform || device.cdpInfo?.softwareVersion) {
        hasGoodInfo = true;
        reasons.push('CDP info');
      }
      if (device.profile?.openPorts?.some((p) => p.isOpen)) {
        hasGoodInfo = true;
        reasons.push('profile ports');
      }
      if (device.profile?.httpInfo?.server) {
        hasGoodInfo = true;
        reasons.push('HTTP server');
      }
    }

    if (!hasGoodInfo) {
      return;
    }

    try {
      logger.info(LogComponents.DISCOVERY, 'Triggering auto vulnerability scan', {
        ip,
        reasons: reasons.join(', '),
      });
      const params: VulnScanRequest = { ip };
      await submitJob({ kind: 'vuln-scan', params });
    } catch (error) {
      logger.debug(LogComponents.DISCOVERY, 'Failed to trigger vulnerability scan', {
        error: error instanceof Error ? error.message : String(error),
      });
    }
  };

  // Returns the failure instead of showing it: the operator's button shows it,
  // the automatic scans only log it.
  const runDeepScan = async (ip: string): Promise<ActionErrorValue | null> => {
    setScanningDevices((prev) => new Set(prev).add(ip));
    const device = data?.devices.find((d) => d.ip === ip);
    let failure: ActionErrorValue | null = null;

    try {
      const request: PortScanRequest = { target: ip, ports: COMMON_PORTS };
      const apiResponse = await api.post<PortScanResponse>(
        '/api/v1/security/discovery/portscan',
        request,
      );

      // Transform backend response to frontend format
      const results: PortScanResult[] = apiResponse.services.map((svc) => ({
        port: svc.port,
        state: svc.state,
        service: svc.service,
        banner: svc.banner,
        version: svc.version,
        rtt: 0, // Backend doesn't return individual RTT per port
      }));
      setScanResults((prev) => {
        const next = new Map(prev);
        next.set(ip, {
          target: apiResponse.ip,
          results: results,
          scannedAt: new Date(),
        });
        // Fixes #904: Limit stored scan results to prevent unbounded memory growth
        const MAX_SCAN_RESULTS = 100;
        if (next.size > MAX_SCAN_RESULTS) {
          const entries = [...next.entries()].sort(
            (a, b) => a[1].scannedAt.getTime() - b[1].scannedAt.getTime(),
          );
          while (next.size > MAX_SCAN_RESULTS && entries.length > 0) {
            const oldest = entries.shift();
            if (oldest) {
              next.delete(oldest[0]);
            }
          }
        }
        return next;
      });

      // If vulnerability scanning is enabled with auto-scan, trigger vuln scan
      if (apiResponse.services.length > 0) {
        await triggerVulnScan(ip, device, apiResponse.services);
      }
    } catch (error) {
      logger.error(LogComponents.DISCOVERY, 'Deep scan failed', error);
      failure = toApiError(error);
    }
    // Not a `finally`: the React Compiler cannot lower one, and the catch
    // above swallows every error, so this always runs.
    setScanningDevices((prev) => {
      const next = new Set(prev);
      next.delete(ip);
      return next;
    });
    return failure;
  };

  const handleDeepScan = async (ip: string): Promise<void> => {
    setDeepScanError(null);
    setDeepScanError(await runDeepScan(ip));
  };

  // Track devices we've already auto-scanned to avoid duplicates
  const autoScannedDevices = useRef<Set<string>>(new Set());

  // Fixes #905: Clear auto-scanned tracking when a new scan cycle starts
  useEffect(() => {
    if (data?.status?.scanning) {
      autoScannedDevices.current.clear();
    }
  }, [data?.status?.scanning]);

  // Auto-scan devices after discovery completes (only if port scanning is enabled).
  // This effect re-runs whenever a scan starts or ends and on every discovery
  // poll, so it fills the free scan slots and a later run takes the rest. A
  // device is marked only when its scan starts: marking ahead of a timer lost
  // every device after the first batch when a re-run cleared the timer (#3092).
  useEffect(() => {
    if (!autoScanSettings.portScanEnabled) {
      return;
    }
    if (!data?.status || data.status.scanning) {
      return;
    }
    const freeSlots = MAX_CONCURRENT_SCANS - scanningDevices.size;
    if (freeSlots <= 0 || !data.devices) {
      return;
    }

    const devicesToScan = data.devices
      .filter(
        (device) =>
          device.ip &&
          !autoScannedDevices.current.has(device.ip) &&
          !scanningDevices.has(device.ip),
      )
      .slice(0, freeSlots);
    if (devicesToScan.length === 0) {
      return;
    }

    logger.info(LogComponents.DISCOVERY, 'Auto-scanning devices for open ports', {
      count: devicesToScan.length,
    });
    for (const device of devicesToScan) {
      autoScannedDevices.current.add(device.ip);
      runDeepScan(device.ip).catch((error: unknown) => {
        logger.error(LogComponents.DISCOVERY, 'Auto port scan failed', error);
      });
    }
  }, [data?.status, data?.devices, runDeepScan, scanningDevices, autoScanSettings.portScanEnabled]);

  // Track devices we've already queued for vuln scan to avoid duplicates
  const vulnScannedDevices = useRef<Set<string>>(new Set());

  // Fixes #905: Clear vuln-scanned tracking when a new scan cycle starts
  useEffect(() => {
    if (data?.status?.scanning) {
      vulnScannedDevices.current.clear();
    }
  }, [data?.status?.scanning]);

  // Auto-trigger vulnerability scans based on device discovery info
  useEffect(() => {
    if (!(autoScanSettings.vulnScanEnabled && autoScanSettings.vulnAutoScan)) {
      return;
    }
    if (!data?.status || data.status.scanning) {
      return;
    }
    if (!data.devices || data.devices.length === 0) {
      return;
    }

    const devicesToVulnScan = data.devices.filter((device) => {
      if (!device.ip) {
        return false;
      }
      if (vulnScannedDevices.current.has(device.ip)) {
        return false;
      }

      const hasGoodInfo =
        device.osGuess ||
        device.lldpInfo?.systemDescription ||
        device.cdpInfo?.platform ||
        device.cdpInfo?.softwareVersion ||
        device.profile?.httpInfo?.server ||
        device.profile?.openPorts?.some((p) => p.isOpen);

      return hasGoodInfo;
    });

    if (devicesToVulnScan.length === 0) {
      return;
    }

    logger.info(
      LogComponents.DISCOVERY,
      'Auto-triggering vulnerability scans for devices with discovery info',
      {
        count: devicesToVulnScan.length,
      },
    );

    // Fixes #928: Track ALL timeout IDs to prevent orphaned recursive timeouts
    const timeoutIds: ReturnType<typeof setTimeout>[] = [];

    const triggerNext = (index: number): void => {
      const device = devicesToVulnScan.at(index);
      if (!device) {
        return;
      }
      // Marked when queued, not before: a re-run clears the pending timers and
      // must find the devices it has not reached yet (#3092).
      vulnScannedDevices.current.add(device.ip);
      triggerVulnScan(device.ip, device).catch((error: unknown) => {
        logger.error(LogComponents.DISCOVERY, 'Auto vulnerability scan failed', error);
      });
      if (index + 1 < devicesToVulnScan.length) {
        const tid = setTimeout(() => triggerNext(index + 1), 200);
        timeoutIds.push(tid);
      }
    };

    const initialId = setTimeout(() => triggerNext(0), 300);
    timeoutIds.push(initialId);
    return (): void => {
      for (const tid of timeoutIds) {
        clearTimeout(tid);
      }
    };
  }, [
    data?.status,
    data?.devices,
    autoScanSettings.vulnScanEnabled,
    autoScanSettings.vulnAutoScan,
    triggerVulnScan,
  ]);

  return { handleDeepScan, deepScanError };
}
