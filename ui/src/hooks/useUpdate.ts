/**
 * useUpdate
 *
 * The opt-in in-place update (S-U1, ADR-0037). One query backs both the
 * settings section and the update-available notice, so turning checking off in
 * Settings hides the notice at once. Every change answers with the whole state,
 * which replaces the cached copy rather than refetching it.
 */

import { type UseQueryResult, useQuery, useQueryClient } from '@tanstack/react-query';
import { api } from '../api';
import type { UpdateResponse } from '../types/generated/update-response';
import type { UpdateSettingsRequest } from '../types/generated/update-settings-request';

const UPDATE_PATH = '/api/v1/update';

export const updateKey = ['update'] as const;

/** How often the open UI rereads the state: the verb's outcome and a run starting or ending. */
const REFRESH_MS = 60_000;

export function useUpdateState(): UseQueryResult<UpdateResponse> {
  return useQuery({
    queryKey: updateKey,
    queryFn: () => api.get<UpdateResponse>(UPDATE_PATH),
    refetchInterval: REFRESH_MS,
  });
}

interface UpdateActions {
  saveSettings: (settings: UpdateSettingsRequest) => Promise<UpdateResponse>;
  checkNow: () => Promise<UpdateResponse>;
  install: () => Promise<UpdateResponse>;
}

/** The admin's changes. Each resolves with the new state, already cached. */
export function useUpdateActions(): UpdateActions {
  const queryClient = useQueryClient();
  const accept = (state: UpdateResponse): UpdateResponse => {
    queryClient.setQueryData(updateKey, state);
    return state;
  };
  return {
    saveSettings: async (settings) =>
      accept(await api.put<UpdateResponse>(`${UPDATE_PATH}/settings`, settings)),
    checkNow: async () => accept(await api.post<UpdateResponse>(`${UPDATE_PATH}/check`)),
    install: async () => accept(await api.post<UpdateResponse>(`${UPDATE_PATH}/install`)),
  };
}
