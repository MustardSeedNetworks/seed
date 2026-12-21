/**
 * Data hook for the device credential vault (/api/v1/device-credentials).
 *
 * The list carries names, kinds and v3 metadata only: secrets are write-only
 * on the server and no response type can carry them. Fetched on mount, so a
 * form that opens after a credential was added sees it. The mutations reload
 * the list; they throw the server's ApiError so the caller can show its
 * message and next step (a delete the server refuses because a target still
 * uses the credential is a 409 with both).
 */

import { useCallback, useEffect, useState } from 'react';
import { api } from '../api/client';
import type {
  Credentials,
  DeviceCredentialListResponse,
} from '../types/generated/device-credential-list-response';
import type { DeviceCredentialRequest } from '../types/generated/device-credential-request';

const ENDPOINT = '/api/v1/device-credentials';

export interface UseDeviceCredentialsResult {
  credentials: Credentials[];
  loading: boolean;
  error: string | null;
  create: (input: DeviceCredentialRequest) => Promise<Credentials>;
  /** A full update: the server stores exactly the secrets this request carries. */
  replace: (id: string, input: DeviceCredentialRequest) => Promise<Credentials>;
  remove: (id: string) => Promise<void>;
}

export function useDeviceCredentials(): UseDeviceCredentialsResult {
  const [credentials, setCredentials] = useState<Credentials[]>([]);
  const [loading, setLoading] = useState<boolean>(true);
  const [error, setError] = useState<string | null>(null);

  const load = useCallback(async (isCancelled: () => boolean = () => false): Promise<void> => {
    await api
      .get<DeviceCredentialListResponse>(ENDPOINT)
      .then((resp) => {
        if (!isCancelled()) {
          setCredentials(resp.credentials ?? []);
          setError(null);
        }
      })
      .catch((err: unknown) => {
        if (!isCancelled()) {
          setError(err instanceof Error ? err.message : 'Failed to load credentials');
        }
      });
    if (!isCancelled()) {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    let cancelled = false;
    void load(() => cancelled);
    return (): void => {
      cancelled = true;
    };
  }, [load]);

  const create = async (input: DeviceCredentialRequest): Promise<Credentials> => {
    const saved = await api.post<Credentials>(ENDPOINT, input);
    await load();
    return saved;
  };

  const replace = async (id: string, input: DeviceCredentialRequest): Promise<Credentials> => {
    const saved = await api.put<Credentials>(`${ENDPOINT}/${encodeURIComponent(id)}`, input);
    await load();
    return saved;
  };

  const remove = async (id: string): Promise<void> => {
    await api.delete<void>(`${ENDPOINT}/${encodeURIComponent(id)}`);
    await load();
  };

  return { credentials, loading, error, create, replace, remove };
}
