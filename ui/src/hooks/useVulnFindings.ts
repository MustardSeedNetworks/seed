/**
 * useVulnFindings
 *
 * A device's persisted vulnerability findings and the operator's triage of
 * them (#899): acknowledge, ignore with a reason, or reopen. The scanner alone
 * resolves a finding, so the UI never offers it.
 */

import {
  type UseMutationResult,
  type UseQueryResult,
  useMutation,
  useQuery,
  useQueryClient,
} from '@tanstack/react-query';
import { api } from '../api';
import type { VulnFindingHistoryResponse } from '../types/generated/vuln-finding-history-response';
import type { VulnFindingStatusRequest } from '../types/generated/vuln-finding-status-request';
import type { VulnFindingStatusResponse } from '../types/generated/vuln-finding-status-response';
import type { VulnFindingsResponse } from '../types/generated/vuln-findings-response';

const FINDINGS_PATH = '/api/v1/security/vulnerabilities/findings';

/** The states an operator can move a finding to. */
export type TriageStatus = 'acknowledged' | 'ignored' | 'new';

export const vulnFindingsKey = (deviceIp: string) =>
  ['vulnerabilities', 'findings', deviceIp] as const;

const historyKey = (id: number) => ['vulnerabilities', 'findings', 'history', id] as const;

export function useVulnFindings(deviceIp: string): UseQueryResult<VulnFindingsResponse> {
  return useQuery({
    queryKey: vulnFindingsKey(deviceIp),
    queryFn: () =>
      api.get<VulnFindingsResponse>(
        `${FINDINGS_PATH}?${new URLSearchParams({ device_ip: deviceIp }).toString()}`,
      ),
  });
}

export function useVulnFindingHistory(
  id: number,
  enabled: boolean,
): UseQueryResult<VulnFindingHistoryResponse> {
  return useQuery({
    queryKey: historyKey(id),
    queryFn: () => api.get<VulnFindingHistoryResponse>(`${FINDINGS_PATH}/${id}/history`),
    enabled,
  });
}

export interface TriageRequest {
  id: number;
  status: TriageStatus;
  reason: string;
}

export function useTriageFinding(
  deviceIp: string,
): UseMutationResult<VulnFindingStatusResponse, Error, TriageRequest> {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ id, status, reason }: TriageRequest) =>
      api.post<VulnFindingStatusResponse>(`${FINDINGS_PATH}/${id}/status`, {
        status,
        reason,
      } satisfies VulnFindingStatusRequest),
    onSuccess: async (_resp, { id }) => {
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: vulnFindingsKey(deviceIp) }),
        queryClient.invalidateQueries({ queryKey: historyKey(id) }),
      ]);
    },
  });
}
