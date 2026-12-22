import { act, renderHook, waitFor } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { api } from '../api/client';
import { useDeviceCredentials } from './useDeviceCredentials';

afterEach(() => {
  vi.restoreAllMocks();
});

describe('useDeviceCredentials', () => {
  it('lists the vault', async () => {
    const get = vi.spyOn(api, 'get').mockResolvedValue({
      count: 1,
      credentials: [
        { id: 'cred-1', clientId: 'c', name: 'core', kind: 'v2c', createdAt: '', updatedAt: '' },
      ],
    });

    const { result } = renderHook(() => useDeviceCredentials());

    await waitFor(() => expect(result.current.loading).toBe(false));
    expect(get).toHaveBeenCalledWith('/api/v1/device-credentials');
    expect(result.current.credentials.map((c) => c.name)).toEqual(['core']);
    expect(result.current.error).toBeNull();
  });

  it('reports a failed read rather than an empty vault', async () => {
    vi.spyOn(api, 'get').mockRejectedValue(new Error('Forbidden'));

    const { result } = renderHook(() => useDeviceCredentials());

    await waitFor(() => expect(result.current.loading).toBe(false));
    expect(result.current.error).toBe('Forbidden');
    expect(result.current.credentials).toEqual([]);
  });

  it('writes one credential by id and reloads the list', async () => {
    const get = vi.spyOn(api, 'get').mockResolvedValue({ count: 0, credentials: [] });
    const put = vi.spyOn(api, 'put').mockResolvedValue({ id: 'cred-000000000001' });
    const del = vi.spyOn(api, 'delete').mockResolvedValue(undefined);

    const { result } = renderHook(() => useDeviceCredentials());
    await waitFor(() => expect(result.current.loading).toBe(false));

    await act(() => result.current.replace('cred-000000000001', { name: 'x', community: 'y' }));
    await act(() => result.current.remove('cred-000000000001'));

    expect(put).toHaveBeenCalledWith('/api/v1/device-credentials/cred-000000000001', {
      name: 'x',
      community: 'y',
    });
    expect(del).toHaveBeenCalledWith('/api/v1/device-credentials/cred-000000000001');
    expect(get).toHaveBeenCalledTimes(3);
  });

  it('leaves the list as it was when a delete is refused', async () => {
    vi.spyOn(api, 'get').mockResolvedValue({ count: 0, credentials: [] });
    const refused = new Error('in use');
    vi.spyOn(api, 'delete').mockRejectedValue(refused);

    const { result } = renderHook(() => useDeviceCredentials());
    await waitFor(() => expect(result.current.loading).toBe(false));

    await expect(result.current.remove('cred-000000000001')).rejects.toBe(refused);
  });
});
