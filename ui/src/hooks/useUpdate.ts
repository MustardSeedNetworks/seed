/**
 * useUpdate
 *
 * The in-place update (S-U1, ADR-0037). One query backs both the settings
 * section and the update-available notice, so turning updates off in Settings
 * hides the notice at once. Every change answers with the whole state, which
 * replaces the cached copy rather than refetching it.
 */

import { type UseQueryResult, useQuery, useQueryClient } from '@tanstack/react-query';
import { api } from '../api';
import { LogComponents, logger } from '../lib/logger';
import type { UpdateChangelogResponse } from '../types/generated/update-changelog-response';
import type { UpdateResponse, UpdateSettings } from '../types/generated/update-response';
import type { UpdateUndoneLogResponse } from '../types/generated/update-undone-log-response';

const UPDATE_PATH = '/api/v1/update';

export const updateKey = ['update'] as const;

/** How often the open UI rereads the state: the verb's outcome and a run starting or ending. */
const REFRESH_MS = 60_000;

export type UpdateMode = UpdateSettings['mode'];

export function useUpdateState(): UseQueryResult<UpdateResponse> {
  return useQuery({
    queryKey: updateKey,
    queryFn: () => api.get<UpdateResponse>(UPDATE_PATH),
    refetchInterval: REFRESH_MS,
  });
}

/**
 * The notes from the running release up to `target`, the newer release the
 * last check found. The server answers 409 while updates are off or before a
 * newer release is found, so the caller enables it only once one is; the notes
 * of a published release do not change, so one fetch per target is enough.
 */
export function useUpdateChangelog(
  target: string | undefined,
  enabled: boolean,
): UseQueryResult<UpdateChangelogResponse> {
  return useQuery({
    queryKey: [...updateKey, 'changelog', target],
    queryFn: () => api.get<UpdateChangelogResponse>(`${UPDATE_PATH}/changelog`),
    enabled: enabled && target !== undefined,
    staleTime: Number.POSITIVE_INFINITY,
    retry: false,
  });
}

/** The last lines an undone release logged. The server answers only an admin. */
export async function loadUndoneLog(): Promise<readonly string[]> {
  return (await api.get<UpdateUndoneLogResponse>(`${UPDATE_PATH}/undone/log`)).lines;
}

interface UpdateActions {
  setMode: (mode: UpdateMode) => Promise<UpdateResponse>;
  checkNow: () => Promise<UpdateResponse>;
  install: () => Promise<UpdateResponse>;
  rollback: (version: string) => Promise<UpdateResponse>;
}

/**
 * The admin's changes. Each resolves with the new state, already cached; its
 * `updater` says why an install or a rollback was refused, if that is why.
 */
export function useUpdateActions(): UpdateActions {
  const queryClient = useQueryClient();
  const accept = (state: UpdateResponse): UpdateResponse => {
    queryClient.setQueryData(updateKey, state);
    return state;
  };
  // A refusal because nothing on the host would start the update is part of the
  // state, which says what helps in the user's language: the pages show that.
  const request = async (path: string, body?: { version: string }): Promise<UpdateResponse> => {
    try {
      return accept(await api.post<UpdateResponse>(`${UPDATE_PATH}/${path}`, body));
    } catch (error) {
      const now = await api.get<UpdateResponse>(UPDATE_PATH).catch((unread: unknown) => {
        logger.warn(
          LogComponents.SYSTEM,
          'Could not read the update state after a refusal',
          unread,
        );
        return null;
      });
      if (now?.updater) {
        return accept(now);
      }
      throw error;
    }
  };
  return {
    setMode: async (mode) =>
      accept(await api.put<UpdateResponse>(`${UPDATE_PATH}/settings`, { mode })),
    checkNow: async () => accept(await api.post<UpdateResponse>(`${UPDATE_PATH}/check`)),
    install: () => request('install'),
    rollback: (version) => request('rollback', { version }),
  };
}
