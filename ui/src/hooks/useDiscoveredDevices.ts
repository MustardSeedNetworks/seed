// biome-ignore-all lint/style/noInferrableTypes: useExplicitType requires types on default params
/**
 * useDiscoveredDevices Hook
 *
 * Fetches and manages discovered network devices for use in the DeviceSelector.
 * This hook provides filtered and grouped device data from the network discovery API.
 *
 * Features:
 * - Fetches discovered devices from the API
 * - Groups devices by type (Router, Switch, Workstation, etc.)
 * - Provides loading and error states
 * - Auto-refresh support
 *
 * Usage:
 * ```typescript
 * const { devices, groupedDevices, isLoading, error, refresh } = useDiscoveredDevices();
 * ```
 */

import { toApiError } from '@mustardseednetworks/auth-ui/errors';
import type { ActionErrorValue } from '@mustardseednetworks/ui-shared/ActionError';
import { useEffect, useState } from 'react';
import { api } from '../api';
import { LogComponents, logger } from '../lib/logger';
import type { DeviceDiscoveryStatusResponse } from '../types/generated/device-discovery-status-response';
import type { DevicesResponse } from '../types/generated/devices-response';
import type { DiscoveredDevice } from '../types/generated/engine-discovery-response';

export type { DiscoveredDevice };

/** Grouped devices by type */
export interface GroupedDevices {
  routers: DiscoveredDevice[];
  switches: DiscoveredDevice[];
  servers: DiscoveredDevice[];
  workstations: DiscoveredDevice[];
  printers: DiscoveredDevice[];
  phones: DiscoveredDevice[];
  other: DiscoveredDevice[];
}

/**
 * Categorizes a device based on its profile and metadata.
 * Returns one of: router, switch, server, workstation, printer, phone, other
 */
function categorizeDevice(device: DiscoveredDevice): string {
  const deviceType = device.profile?.deviceType?.toLowerCase() || '';

  // Check router first
  if (device.isRouter || deviceType.includes('router')) {
    return 'router';
  }

  // Check for switch
  if (deviceType.includes('switch')) {
    return 'switch';
  }

  // Check for printer
  if (deviceType.includes('printer')) {
    return 'printer';
  }

  // Check for server
  if (
    deviceType.includes('server') ||
    deviceType.includes('nas') ||
    deviceType.includes('storage')
  ) {
    return 'server';
  }

  // Check for phone/mobile
  if (
    deviceType.includes('phone') ||
    deviceType.includes('mobile') ||
    deviceType.includes('smartphone')
  ) {
    return 'phone';
  }

  // Check for workstation/computer
  if (
    deviceType.includes('computer') ||
    deviceType.includes('desktop') ||
    deviceType.includes('laptop') ||
    deviceType.includes('workstation') ||
    deviceType.includes('pc')
  ) {
    return 'workstation';
  }

  return 'other';
}

/**
 * Groups devices by their categorized type.
 */
function groupDevicesByType(devices: DiscoveredDevice[]): GroupedDevices {
  const grouped: GroupedDevices = {
    routers: [],
    switches: [],
    servers: [],
    workstations: [],
    printers: [],
    phones: [],
    other: [],
  };

  for (const device of devices) {
    const category = categorizeDevice(device);
    switch (category) {
      case 'router':
        grouped.routers.push(device);
        break;
      case 'switch':
        grouped.switches.push(device);
        break;
      case 'server':
        grouped.servers.push(device);
        break;
      case 'workstation':
        grouped.workstations.push(device);
        break;
      case 'printer':
        grouped.printers.push(device);
        break;
      case 'phone':
        grouped.phones.push(device);
        break;
      default:
        grouped.other.push(device);
    }
  }

  return grouped;
}

/**
 * Gets a display name for a device, prioritizing hostname over IP.
 */
export function getDeviceDisplayName(device: DiscoveredDevice): string {
  if (device.displayName) {
    return device.displayName;
  }
  if (device.hostname) {
    return device.hostname;
  }
  return device.ip;
}

/**
 * Custom hook for fetching and managing discovered network devices.
 */
export function useDiscoveredDevices(autoRefresh: boolean = false): {
  devices: DiscoveredDevice[];
  groupedDevices: GroupedDevices;
  status: DeviceDiscoveryStatusResponse | null;
  isLoading: boolean;
  error: ActionErrorValue | null;
  refresh: () => Promise<void>;
} {
  const [devices, setDevices] = useState<DiscoveredDevice[]>([]);
  const [status, setStatus] = useState<DeviceDiscoveryStatusResponse | null>(null);
  const [isLoading, setIsLoading] = useState(true);
  const [error, setError] = useState<ActionErrorValue | null>(null);

  /**
   * Fetches discovered devices from the API.
   */
  const fetchDevices = async (): Promise<void> => {
    setError(null);
    // /api/v1/security/devices returns the discovered network devices
    // (not /api/v1/discovery which returns LLDP/CDP protocol neighbors)
    await api
      .get<DevicesResponse>('/api/v1/security/devices')
      .then((data) => {
        setDevices(data.devices);
        setStatus(data.status);
      })
      .catch((err: unknown) => {
        setError(toApiError(err));
        logger.error(LogComponents.DEVICES, 'Failed to fetch discovered devices', err, {
          endpoint: '/api/v1/security/devices',
        });
      });
    setIsLoading(false);
  };

  /**
   * Manually refresh the device list.
   */
  const refresh = async () => {
    setIsLoading(true);
    await fetchDevices();
  };

  // Initial fetch
  useEffect(() => {
    fetchDevices().catch((err: unknown) => {
      logger.error(LogComponents.DEVICES, 'Device list fetch failed unexpectedly', err);
    });
  }, [fetchDevices]);

  // Auto-refresh if enabled
  useEffect(() => {
    if (!autoRefresh) {
      return;
    }

    const interval: ReturnType<typeof setInterval> = setInterval(() => {
      fetchDevices().catch((err: unknown) => {
        logger.error(LogComponents.DEVICES, 'Device list refresh failed unexpectedly', err);
      });
    }, 10000); // Refresh every 10 seconds

    return (): void => clearInterval(interval);
  }, [autoRefresh, fetchDevices]);

  // Group devices by type
  const groupedDevices = groupDevicesByType(devices);

  return {
    devices,
    groupedDevices,
    status,
    isLoading,
    error,
    refresh,
  };
}
