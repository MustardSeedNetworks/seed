/**
 * useSnmpAnomalies
 *
 * The active anomalies the SNMP rules raised on polled devices: interface
 * errors, FCS errors, discards, utilization, CPU, memory, disk, restarts and
 * spanning-tree changes. Pro only (anomaly_detection), so an unlicensed
 * session never asks.
 */

import { type UseQueryResult, useQuery } from '@tanstack/react-query';
import { api } from '../api';
import { useLicense } from '../contexts/LicenseContext';
import type { SNMPAnomaliesResponse } from '../types/generated/snmp-anomalies-response';

export const snmpAnomaliesKey = ['anomalies', 'snmp'] as const;

export function useSnmpAnomalies(): UseQueryResult<SNMPAnomaliesResponse> {
  const { hasFeature } = useLicense();
  return useQuery({
    queryKey: snmpAnomaliesKey,
    queryFn: () => api.get<SNMPAnomaliesResponse>('/api/v1/telemetry/snmp/anomalies'),
    enabled: hasFeature('anomaly_detection'),
    // The poller runs every few minutes; a minute is soon enough to show a
    // finding it raised.
    refetchInterval: 60 * 1000,
  });
}
