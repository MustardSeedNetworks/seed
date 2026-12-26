/**
 * The interface Seed uses, as the daemon tells it. It is read again and again
 * because it can change without this page: Seed goes back by itself to a chosen
 * interface that was missing, a cable is pulled, or someone else selects one.
 */

import { type UseQueryResult, useQuery } from '@tanstack/react-query';
import { api } from '../api';
import type { InterfaceSelectionResponse } from '../types/generated/interface-selection-response';

export const interfaceSelectionKey = ['interface-selection'];

const REFRESH_MS = 30_000;

export function useInterfaceSelection(
  isAuthenticated = true,
): UseQueryResult<InterfaceSelectionResponse> {
  return useQuery({
    queryKey: interfaceSelectionKey,
    queryFn: () => api.get<InterfaceSelectionResponse>('/api/v1/interface'),
    refetchInterval: REFRESH_MS,
    enabled: isAuthenticated,
  });
}
