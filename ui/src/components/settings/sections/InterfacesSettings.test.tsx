/**
 * An interface added in Settings shows in the list at once (UI-SEED-41, #3066).
 *
 * The section reads its lists through getters it calls while rendering. They
 * used to read a ref and never change identity, so the React Compiler cached
 * their first result and the list stayed as it was until the drawer remounted.
 * The real interface helpers run here over the profile store; only the PUT is
 * stubbed.
 */
import { act, render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { useProfileStore } from '../../../stores/profileStore';
import type { ProfileRequest } from '../../../types/generated/profile-request';
import type { Profile } from '../../../types/profile';
import { InterfacesSettings } from './InterfacesSettings';

const { mockPut } = vi.hoisted(() => ({
  mockPut: vi.fn<(path: string, body: ProfileRequest) => Promise<unknown>>(),
}));
vi.mock('../../../api', () => ({ api: { put: mockPut } }));
vi.mock('../../../contexts/RoleContext', () => ({ useRole: () => ({ canWrite: true }) }));
vi.mock('../../../contexts/LicenseContext', () => ({
  useLicense: () => ({ status: { features: ['multi_interface'] } }),
}));
vi.mock('../../../contexts/profileContext', async () => ({
  useProfileContext: (await import('../../../contexts/useProfileInterfaces')).useProfileInterfaces,
}));

const EMPTY_PROFILE: Profile = {
  id: 'default',
  name: 'Default',
  description: '',
  config: { interfaces: { ethernet: [], wifi: [] } },
  isDefault: true,
  createdAt: '2026-12-21T00:00:00Z',
  updatedAt: '2026-12-21T00:00:00Z',
};

describe('InterfacesSettings', () => {
  beforeEach(() => {
    // The daemon answers a save with the profile it stored.
    mockPut
      .mockReset()
      .mockImplementation((_path, sent) => Promise.resolve({ ...EMPTY_PROFILE, ...sent }));
    act(() => useProfileStore.getState().setActiveProfile(EMPTY_PROFILE));
  });

  it('lists an added interface without reopening Settings, and clears the field', async () => {
    render(<InterfacesSettings />);
    await userEvent.click(screen.getByRole('button', { expanded: false }));
    expect(screen.getByTestId('interface-group-ethernet').querySelectorAll('li')).toHaveLength(0);

    await userEvent.type(screen.getByTestId('add-ethernet-input'), 'e2e-eth9');
    await userEvent.click(screen.getByTestId('add-ethernet-button'));

    expect(await screen.findByTestId('interface-row-ethernet-e2e-eth9')).toBeInTheDocument();
    expect(screen.getByTestId('add-ethernet-input')).toHaveValue('');
    expect(mockPut).toHaveBeenCalledExactlyOnceWith(
      '/api/v1/profiles/default',
      expect.objectContaining({
        config: { interfaces: { ethernet: [{ name: 'e2e-eth9', enabled: true }], wifi: [] } },
      }),
    );
  });
});
