/**
 * ProfileSelector.failures.test.tsx — a refused switch stays visible in the menu.
 */
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';
import type { Profile } from '../../types/profile';
import { ProfileSelector } from './ProfileSelector';

const profile = (id: string): Profile => ({
  id,
  name: id,
  description: '',
  config: {},
  isDefault: false,
  createdAt: '2026-10-05T00:00:00Z',
  updatedAt: '2026-10-05T00:00:00Z',
});

describe('ProfileSelector — refused switch', () => {
  it('keeps the menu open with the message, hint and request id', async () => {
    const onSwitch = vi.fn(async () => ({
      ok: false as const,
      error: { message: 'M', hint: 'H', requestId: 'R' },
    }));
    const profiles = [profile('alpha'), profile('beta')];
    const { rerender } = render(
      <ProfileSelector
        profiles={profiles}
        activeProfile={profiles[0] ?? null}
        onSwitch={onSwitch}
      />,
    );

    await userEvent.click(screen.getByRole('button', { expanded: false }));
    await userEvent.click(screen.getByRole('option', { name: /beta/ }));

    const box = await screen.findByTestId('profile-switch-action-error');
    expect(box).toHaveTextContent('M');
    expect(box).toHaveTextContent('H');
    expect(box).toHaveTextContent('R');

    rerender(
      <ProfileSelector
        profiles={profiles}
        activeProfile={profiles[0] ?? null}
        onSwitch={onSwitch}
      />,
    );
    expect(screen.getByTestId('profile-switch-action-error')).toBeInTheDocument();

    rerender(
      <ProfileSelector
        profiles={profiles}
        activeProfile={profiles[1] ?? null}
        onSwitch={onSwitch}
      />,
    );
    expect(screen.queryByTestId('profile-switch-action-error')).not.toBeInTheDocument();
  });
});
