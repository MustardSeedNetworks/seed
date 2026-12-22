/**
 * useDeviceAuthorizations
 *
 * The class an operator gave each discovered device, keyed by hardware
 * address: authorized, neighbor, flagged or unauthorized. A device with no
 * class is unknown and is not in the list.
 */

import {
  type UseMutationResult,
  type UseQueryResult,
  useMutation,
  useQuery,
  useQueryClient,
} from '@tanstack/react-query';
import { api } from '../api';
import type { DeviceAuthorizationRequest } from '../types/generated/device-authorization-request';
import type { DeviceAuthorizationResponse } from '../types/generated/device-authorization-response';
import type { DeviceAuthorizationsResponse } from '../types/generated/device-authorizations-response';
import { wiredAnomaliesKey } from './useWiredAnomalies';

export const DEVICE_CLASSES = [
  'unknown',
  'authorized',
  'neighbor',
  'flagged',
  'unauthorized',
] as const;

export type DeviceClass = (typeof DEVICE_CLASSES)[number];

const deviceAuthorizationsKey = ['devices', 'authorizations'] as const;

export function useDeviceAuthorizations(): UseQueryResult<DeviceAuthorizationsResponse> {
  return useQuery({
    queryKey: deviceAuthorizationsKey,
    queryFn: () => api.get<DeviceAuthorizationsResponse>('/api/v1/security/devices/authorizations'),
  });
}

/** The class of the device at mac, unknown until the list has loaded. */
export function classOf(data: DeviceAuthorizationsResponse | undefined, mac: string): DeviceClass {
  const key = mac.toUpperCase();
  const raw = data?.authorizations.find((a) => a.mac === key)?.class;
  return DEVICE_CLASSES.find((c) => c === raw) ?? 'unknown';
}

export function useSetDeviceAuthorization(
  mac: string,
): UseMutationResult<DeviceAuthorizationResponse, Error, DeviceClass> {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (deviceClass: DeviceClass) =>
      api.put<DeviceAuthorizationResponse>(
        `/api/v1/security/devices/${encodeURIComponent(mac)}/authorization`,
        { class: deviceClass } satisfies DeviceAuthorizationRequest,
      ),
    onSuccess: async () => {
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: deviceAuthorizationsKey }),
        queryClient.invalidateQueries({ queryKey: wiredAnomaliesKey }),
      ]);
    },
  });
}
