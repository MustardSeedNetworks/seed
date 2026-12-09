/**
 * useTelemetryHistory
 *
 * The last day of the selected interface's gateway latency and loss, DNS query
 * time and link state, one point per hour (#325). The Gateway, DNS and Link
 * cards share one cached query, so a dashboard showing all three asks once.
 */

import { type UseQueryResult, useQuery } from '@tanstack/react-query';
import { api } from '../api';
import type { TelemetryHistoryResponse } from '../types/generated/telemetry-history-response';

export const telemetryHistoryKey = ['history', 'telemetry'] as const;

export function useTelemetryHistory(): UseQueryResult<TelemetryHistoryResponse> {
  return useQuery({
    queryKey: telemetryHistoryKey,
    queryFn: () => api.get<TelemetryHistoryResponse>('/api/v1/history/telemetry'),
    // The engine samples every minute into hourly buckets; five minutes keeps
    // the hour in progress current without polling for a line that barely moves.
    refetchInterval: 5 * 60 * 1000,
    staleTime: 60 * 1000,
  });
}
