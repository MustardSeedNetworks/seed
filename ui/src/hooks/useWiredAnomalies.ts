/**
 * useWiredAnomalies
 *
 * The active anomalies Seed found on the wire itself: duplicate IP addresses
 * and rogue DHCP servers. Pro only (anomaly_detection), so an unlicensed
 * session never asks.
 */

import { type UseQueryResult, useQuery } from '@tanstack/react-query';
import { api } from '../api';
import { useLicense } from '../contexts/LicenseContext';
import type { WiredAnomaliesResponse } from '../types/generated/wired-anomalies-response';

export const wiredAnomaliesKey = ['anomalies', 'wired'] as const;

export function useWiredAnomalies(): UseQueryResult<WiredAnomaliesResponse> {
  const { hasFeature } = useLicense();
  return useQuery({
    queryKey: wiredAnomaliesKey,
    queryFn: () => api.get<WiredAnomaliesResponse>('/api/v1/telemetry/wired/anomalies'),
    enabled: hasFeature('anomaly_detection'),
    // Discovery sweeps and DHCP offers arrive on their own schedule; a minute
    // matches the SNMP findings beside them.
    refetchInterval: 60 * 1000,
  });
}
