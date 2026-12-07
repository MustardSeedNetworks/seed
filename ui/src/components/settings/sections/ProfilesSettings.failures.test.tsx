import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';
import { ProfilesSettings } from './ProfilesSettings';

const switchProfile = vi.fn();

vi.mock('../../../contexts/profileContext', () => ({
  useProfileContext: () => ({
    profiles: [
      { id: 'a', name: 'Office' },
      { id: 'b', name: 'Lab' },
    ],
    activeProfile: { id: 'a', name: 'Office' },
    switchProfile,
    isLoading: false,
  }),
}));

describe('ProfilesSettings', () => {
  it('shows why a profile switch was refused, with its next step and request id', async () => {
    switchProfile.mockResolvedValue({
      ok: false,
      error: {
        code: 'precondition',
        message: 'Profile switch refused.',
        hint: 'Do H.',
        requestId: 'R-1',
      },
    });
    const user = userEvent.setup();
    render(<ProfilesSettings onManage={vi.fn()} />);
    await user.click(
      screen.getByTestId('profiles-settings-section').querySelector('button') as HTMLElement,
    );
    await user.click(screen.getByLabelText('Lab'));

    const shown = await screen.findByTestId('profiles-switch-action-error');
    expect(shown).toHaveTextContent('Profile switch refused.');
    expect(shown).toHaveTextContent('Do H.');
    expect(shown).toHaveTextContent('R-1');
  });

  it('shows nothing when the switch succeeds', async () => {
    switchProfile.mockResolvedValue({ ok: true, value: undefined });
    const user = userEvent.setup();
    render(<ProfilesSettings onManage={vi.fn()} />);
    await user.click(
      screen.getByTestId('profiles-settings-section').querySelector('button') as HTMLElement,
    );
    await user.click(screen.getByLabelText('Lab'));
    await waitFor(() => expect(switchProfile).toHaveBeenCalledWith('b'));
    expect(screen.queryByTestId('profiles-switch-action-error')).toBeNull();
  });
});
