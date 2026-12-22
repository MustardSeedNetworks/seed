/**
 * Data hooks for Windows inventory (P-D11, ADR-0034): the hosts Seed reads
 * over WinRM, a collection run, and the last inventory of one host. Any role
 * reads; an operator changes hosts and starts runs.
 */

import { useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError, api } from '../api/client';
import type { JobResponse } from '../types/generated/job-response';
import type { WMIInventoryResponse } from '../types/generated/wmi-inventory-response';
import type { WMITargetListResponse } from '../types/generated/wmi-target-list-response';
import type { WMITargetRequest } from '../types/generated/wmi-target-request';
import type { WMITargetResponse } from '../types/generated/wmi-target-response';
import { type UseJobRunResult, useJobRun } from './useJobRun';

const HOSTS = '/api/v1/wmi-targets';
const KEY = 'windows-inventory';

/** The collection job's result (internal/wmi RunResult), of which the page shows the counts. */
export interface CollectionResult {
  succeeded: number;
  failed: number;
}

function hostPath(id: string): string {
  return `${HOSTS}/${encodeURIComponent(id)}`;
}

export function saveWindowsHost(input: WMITargetRequest, id?: string): Promise<WMITargetResponse> {
  return id
    ? api.put<WMITargetResponse>(hostPath(id), input)
    : api.post<WMITargetResponse>(HOSTS, input);
}

/** Deleting a host deletes its inventory with it. */
export function deleteWindowsHost(id: string): Promise<void> {
  return api.delete<void>(hostPath(id));
}

/** Pins the pending certificate; the fingerprint is the one the operator was shown. */
export function confirmHostCertificate(id: string, fingerprint: string): Promise<void> {
  return api.put<void>(`${HOSTS}/${encodeURIComponent(id)}/certificate`, { fingerprint });
}

export function forgetHostCertificate(id: string): Promise<void> {
  return api.delete<void>(`${HOSTS}/${encodeURIComponent(id)}/certificate`);
}

export function useWindowsHosts() {
  return useQuery({
    queryKey: [KEY, 'hosts'],
    queryFn: () => api.get<WMITargetListResponse>(HOSTS),
  });
}

/** The host's last inventory, or null while no collection of it has succeeded. */
export function useHostInventory(id: string) {
  return useQuery({
    queryKey: [KEY, 'inventory', id],
    queryFn: async (): Promise<WMIInventoryResponse | null> => {
      try {
        return await api.get<WMIInventoryResponse>(`${HOSTS}/${encodeURIComponent(id)}/inventory`);
      } catch (err: unknown) {
        if (err instanceof ApiError && err.status === 404) {
          return null;
        }
        throw err;
      }
    },
  });
}

/** Re-reads the hosts and the open inventory. */
export function useReloadWindowsInventory(): () => void {
  const client = useQueryClient();
  return () => void client.invalidateQueries({ queryKey: [KEY] });
}

export function useCollection(): Pick<UseJobRunResult<CollectionResult>, 'run'> & {
  /** Collects from the given hosts, or from every host when none are given. */
  start: (targetIds?: string[]) => Promise<void>;
} {
  const reload = useReloadWindowsInventory();
  const { run, start } = useJobRun(isCollectionResult, reload);
  return {
    run,
    start: (targetIds) =>
      start(() => api.post<JobResponse>('/api/v1/wmi-runs', targetIds ? { targetIds } : {})),
  };
}

function isCollectionResult(value: unknown): value is CollectionResult {
  return (
    typeof value === 'object' &&
    value !== null &&
    typeof (value as CollectionResult).succeeded === 'number' &&
    typeof (value as CollectionResult).failed === 'number'
  );
}
