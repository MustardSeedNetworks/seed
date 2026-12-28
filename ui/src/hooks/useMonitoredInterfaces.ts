/**
 * The interfaces whose link Seed watches (D-SEED-377), beside those this
 * computer has. The daemon reports a link change on the live stream, which is
 * what refreshes the list; it is also read again on a timer, because the
 * stream needs a license.
 */

import { type UseQueryResult, useQuery, useQueryClient } from '@tanstack/react-query';
import { api } from '../api';
import { useApiActionError } from '../components/ui/ApiActionError';
import type { CategorizedInterfacesResponse } from '../types/generated/categorized-interfaces-response';
import type { MonitoredInterfacesResponse } from '../types/generated/monitored-interfaces-response';
import type { SetMonitoredInterfacesRequest } from '../types/generated/set-monitored-interfaces-request';

const PATH = '/api/v1/interfaces/monitored';
const REFRESH_MS = 30_000;

export const monitoredInterfacesKey = ['interfaces-monitored'];

export function useMonitoredInterfaces(): UseQueryResult<MonitoredInterfacesResponse> {
  return useQuery({
    queryKey: monitoredInterfacesKey,
    queryFn: () => api.get<MonitoredInterfacesResponse>(PATH),
    refetchInterval: REFRESH_MS,
    staleTime: 0,
  });
}

/** Names of the interfaces this computer has, as Settings and TFTP offer them. */
export function useInterfaceList(): UseQueryResult<CategorizedInterfacesResponse> {
  return useQuery({
    queryKey: ['interfaces'],
    queryFn: () => api.get<CategorizedInterfacesResponse>('/api/v1/interfaces'),
    refetchInterval: REFRESH_MS,
    staleTime: 0,
  });
}

/** Puts one interface on the list or takes it off. */
export function useSetMonitored() {
  const queryClient = useQueryClient();
  const { run, ...action } = useApiActionError([]);

  const setMonitored = (name: string, watched: boolean) =>
    run(async () => {
      // PUT replaces the whole list, and someone else may have changed it.
      const { interfaces } = await api.get<MonitoredInterfacesResponse>(PATH);
      const others = interfaces.map((entry) => entry.name).filter((other) => other !== name);
      const request: SetMonitoredInterfacesRequest = {
        interfaces: watched ? [...others, name] : others,
      };
      const saved = await api.put<MonitoredInterfacesResponse>(PATH, request);
      await queryClient.cancelQueries({ queryKey: monitoredInterfacesKey });
      queryClient.setQueryData(monitoredInterfacesKey, saved);
    });

  return { ...action, setMonitored };
}
