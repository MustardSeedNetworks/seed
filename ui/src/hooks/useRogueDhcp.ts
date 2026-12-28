/**
 * useRogueDhcp
 *
 * The settings of the rogue DHCP server detection, whether it runs, and the
 * DHCP servers it found. The server starts or stops it as part of a save, so
 * the state is read again right after one.
 */

import {
  type UseMutationResult,
  type UseQueryResult,
  useMutation,
  useQuery,
  useQueryClient,
} from '@tanstack/react-query';
import { api } from '../api';
import type { RogueDHCPConfigResponse } from '../types/generated/rogue-dhcp-config-response';
import type { RogueDHCPResponse } from '../types/generated/rogue-dhcp-response';
import type { RogueServersResponse } from '../types/generated/rogue-servers-response';

export type RogueDhcpSettingsUpdate = Omit<RogueDHCPConfigResponse, 'interface'>;

const configKey = ['rogue-dhcp', 'config'] as const;
const stateKey = ['rogue-dhcp', 'state'] as const;
const serversKey = ['rogue-dhcp', 'servers'] as const;

/** An offer, an approval or a link that came back changes these without a save. */
const LIVE = { staleTime: 0, refetchInterval: 15_000 };

export function useRogueDhcpConfig(): UseQueryResult<RogueDHCPConfigResponse> {
  return useQuery({
    queryKey: configKey,
    queryFn: () => api.get<RogueDHCPConfigResponse>('/api/v1/telemetry/dhcp/rogue/config'),
  });
}

export function useRogueDhcpState(): UseQueryResult<RogueDHCPResponse> {
  return useQuery({
    queryKey: stateKey,
    queryFn: () => api.get<RogueDHCPResponse>('/api/v1/telemetry/dhcp/rogue'),
    ...LIVE,
  });
}

export function useRogueDhcpServers(): UseQueryResult<RogueServersResponse> {
  return useQuery({
    queryKey: serversKey,
    queryFn: () => api.get<RogueServersResponse>('/api/v1/telemetry/dhcp/rogue/servers'),
    ...LIVE,
  });
}

export function useSaveRogueDhcp(): UseMutationResult<
  RogueDHCPConfigResponse,
  Error,
  RogueDhcpSettingsUpdate
> {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (update: RogueDhcpSettingsUpdate) =>
      api.put<RogueDHCPConfigResponse>('/api/v1/telemetry/dhcp/rogue/config', update),
    onSuccess: async (saved) => {
      queryClient.setQueryData(configKey, saved);
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: stateKey }),
        queryClient.invalidateQueries({ queryKey: serversKey }),
      ]);
    },
  });
}
