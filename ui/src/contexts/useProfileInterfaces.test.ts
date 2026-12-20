/**
 * Choosing an interface rewrites the active profile with PUT, which replaces
 * the whole profile. Leaving isDefault out demoted the only profile on a fresh
 * install, so every page then read "no profile is active".
 */

import { act, renderHook } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { useProfileStore } from '../stores/profileStore';
import type { Profile } from '../types/profile';
import { useProfileInterfaces } from './useProfileInterfaces';

const { mockPut } = vi.hoisted(() => ({
  mockPut: vi.fn<(path: string, body: unknown) => Promise<unknown>>(),
}));
vi.mock('../api', () => ({ api: { put: mockPut } }));

const PROFILE: Profile = {
  id: 'default',
  name: 'Default',
  description: 'The profile a fresh install starts with',
  config: { interfaces: { ethernet: [{ name: 'eth0', enabled: true }], wifi: [] } },
  isDefault: true,
  createdAt: '2026-12-19T00:00:00Z',
  updatedAt: '2026-12-19T00:00:00Z',
};

describe('useProfileInterfaces', () => {
  beforeEach(() => {
    mockPut.mockReset();
    mockPut.mockResolvedValue({});
  });

  it.each([true, false])('keeps isDefault %s when it selects an interface', async (isDefault) => {
    useProfileStore.getState().setActiveProfile({ ...PROFILE, isDefault });
    const { result } = renderHook(() => useProfileInterfaces());

    let saved = false;
    await act(async () => {
      saved = await result.current.setEthernetInterface('eth1');
    });

    expect(saved).toBe(true);
    expect(mockPut).toHaveBeenCalledWith(
      '/api/v1/profiles/default',
      expect.objectContaining({
        name: 'Default',
        description: PROFILE.description,
        isDefault,
      }),
    );
  });
});
