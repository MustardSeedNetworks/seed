/**
 * ProfileManagement.failures.test.tsx — a refused profile action explains itself.
 *
 * Activate, clone and export used to fail as `false`/`null` the card never
 * read. Each now shows the server's message, next step and request id inline,
 * and keeps them until the profile list changes.
 */
import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';
import type { Profile } from '../../types/profile';
import { ProfileManagement } from './ProfileManagement';

const profile = (id: string, isDefault: boolean): Profile => ({
  id,
  name: id,
  description: '',
  config: {},
  isDefault,
  createdAt: '2026-10-05T00:00:00Z',
  updatedAt: '2026-10-05T00:00:00Z',
});

const refusal = {
  ok: false as const,
  error: { message: 'M', hint: 'H', requestId: 'R', code: 'precondition' },
};

const { context } = vi.hoisted(() => ({
  context: {
    profiles: [] as Profile[],
    activeProfile: null as Profile | null,
    isLoading: false,
    error: null,
    createProfile: vi.fn(),
    updateProfile: vi.fn(),
    deleteProfile: vi.fn(),
    switchProfile: vi.fn(),
    duplicateProfile: vi.fn(),
    downloadProfiles: vi.fn(),
  },
}));

vi.mock('../../contexts/profileContext', () => ({ useProfileContext: () => context }));
vi.mock('../../contexts/RoleContext', () => ({ useRole: () => ({ canWrite: true }) }));

context.profiles = [profile('alpha', true), profile('beta', false)];
context.activeProfile = context.profiles[0] ?? null;

describe('ProfileManagement — refused actions', () => {
  it('shows a refused activation and keeps it across a rerender', async () => {
    context.switchProfile.mockResolvedValue(refusal);
    const { rerender } = render(<ProfileManagement onClose={vi.fn()} />);

    await userEvent.click(screen.getByRole('button', { name: 'Activate' }));

    const box = await screen.findByTestId('profile-action-error');
    expect(box).toHaveTextContent('M');
    expect(box).toHaveTextContent('H');
    expect(box).toHaveTextContent('R');

    rerender(<ProfileManagement onClose={vi.fn()} />);
    expect(screen.getByTestId('profile-action-error')).toHaveTextContent('H');
  });

  it('shows a refused export next to the export button', async () => {
    context.downloadProfiles.mockResolvedValue(refusal);
    render(<ProfileManagement onClose={vi.fn()} />);

    await userEvent.click(screen.getByRole('button', { name: 'Export' }));

    expect(await screen.findByTestId('profile-export-action-error')).toHaveTextContent('R');
  });

  it('shows a refused delete inside the confirmation and keeps it open', async () => {
    context.deleteProfile.mockResolvedValue(refusal);
    render(<ProfileManagement onClose={vi.fn()} />);

    await userEvent.click(screen.getByTestId('profile-delete-beta'));
    await userEvent.click(
      within(screen.getByTestId('confirm-dialog')).getByRole('button', { name: 'Delete' }),
    );

    expect(await screen.findByTestId('profile-delete-action-error')).toHaveTextContent('H');
    expect(screen.getByTestId('confirm-dialog')).toBeInTheDocument();
  });
});
