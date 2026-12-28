/**
 * Data hook for the /api/v1/polling-targets surface.
 *
 * Exposes the read-list, the three CRUD mutations, the one-shot poll
 * ("Test target") and the MIB browser's subtree walk as a single
 * object so the page component doesn't have to weave together
 * useEffect, fetch state, and refresh-on-mutate logic itself.
 *
 * The hook is intentionally framework-light: no react-query,
 * no swr. The endpoint count is small and the page is operator-
 * facing (not a hot path), so the cost of bringing in a cache
 * library outweighs the benefit. If a second consumer of these
 * endpoints arrives, lift state into a context first.
 */

import { useEffect, useState } from 'react';
import { api } from '../api/client';
import type { PollingTargetDeleteResponse } from '../types/generated/polling-target-delete-response';
import type { PollingTargetListResponse } from '../types/generated/polling-target-list-response';
import type { PollingTargetRequest } from '../types/generated/polling-target-request';
import type { PollingTargetResponse } from '../types/generated/polling-target-response';
import type { SNMPWalkResponse } from '../types/generated/snmp-walk-response';

const ENDPOINT = '/api/v1/polling-targets';

export interface UsePollingTargetsResult {
  targets: PollingTargetResponse[];
  /**
   * How many the license covers, 0 for any number, how many more the last scan found, and
   * whether polling needs a license that Seed does not run with.
   */
  license: { limit: number; pastLimit: number; needed: boolean };
  loading: boolean;
  error: string | null;
  refresh: () => Promise<void>;
  create: (input: PollingTargetRequest) => Promise<PollingTargetResponse>;
  update: (id: string, input: PollingTargetRequest) => Promise<PollingTargetResponse>;
  remove: (id: string) => Promise<void>;
  /** Deletes those of ids that rest because they were found on another network. */
  removeElsewhere: (ids: string[]) => Promise<void>;
  /** Makes a target that a scan added one that is polled on every network. */
  askEverywhere: (id: string) => Promise<void>;
  /** Polls the target once now and answers it with that poll's outcome. */
  poll: (id: string) => Promise<PollingTargetResponse>;
  /** Walks one subtree of the target, by numeric OID or MIB object name. */
  walk: (id: string, oid: string) => Promise<SNMPWalkResponse>;
}

export function usePollingTargets(): UsePollingTargetsResult {
  const [targets, setTargets] = useState<PollingTargetResponse[]>([]);
  const [license, setLicense] = useState({ limit: 0, pastLimit: 0, needed: false });
  const [loading, setLoading] = useState<boolean>(true);
  const [error, setError] = useState<string | null>(null);

  const refresh = async (): Promise<void> => {
    setLoading(true);
    setError(null);
    await api
      .get<PollingTargetListResponse>(ENDPOINT)
      .then((resp) => {
        setTargets(resp.targets ?? []);
        setLicense({
          limit: resp.limit ?? 0,
          pastLimit: resp.pastLimit ?? 0,
          needed: resp.needsLicense ?? false,
        });
      })
      .catch((err: unknown) => {
        // The api client throws Error on non-2xx; surface the message
        // verbatim so operators see "Failed to list polling targets"
        // (from the handler) or "Network error" (from the client).
        setError(err instanceof Error ? err.message : 'Failed to load polling targets');
      });
    setLoading(false);
  };

  useEffect(() => {
    void refresh();
  }, [refresh]);

  const create = async (input: PollingTargetRequest): Promise<PollingTargetResponse> => {
    const created = await api.post<PollingTargetResponse>(ENDPOINT, input);
    // Re-fetch so the row order, audit columns, and any server-
    // generated defaults (id, collectorChain) reflect what's on
    // disk instead of a partial echo of the input.
    await refresh();
    return created;
  };

  const update = async (
    id: string,
    input: PollingTargetRequest,
  ): Promise<PollingTargetResponse> => {
    const updated = await api.put<PollingTargetResponse>(`${ENDPOINT}/${id}`, input);
    await refresh();
    return updated;
  };

  const remove = async (id: string): Promise<void> => {
    await api.delete(`${ENDPOINT}/${id}`);
    await refresh();
  };

  const removeElsewhere = async (ids: string[]): Promise<void> => {
    await api.post<PollingTargetDeleteResponse>(`${ENDPOINT}/delete-elsewhere`, { ids });
    await refresh();
  };

  const askEverywhere = async (id: string): Promise<void> => {
    await api.post<PollingTargetResponse>(`${ENDPOINT}/${id}/everywhere`);
    await refresh();
  };

  const poll = async (id: string): Promise<PollingTargetResponse> => {
    const polled = await api.post<PollingTargetResponse>(`${ENDPOINT}/${id}/poll`);
    await refresh();
    return polled;
  };

  const walk = (id: string, oid: string): Promise<SNMPWalkResponse> =>
    api.post<SNMPWalkResponse>(`${ENDPOINT}/${id}/walk`, { oid });

  return {
    targets,
    license,
    loading,
    error,
    refresh,
    create,
    update,
    remove,
    removeElsewhere,
    askEverywhere,
    poll,
    walk,
  };
}
