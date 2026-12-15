/**
 * Restart Seed (D-SEED-126): administrators confirm and the page reloads once
 * Seed is back; a refusal is shown; anyone else is told it is admin-only.
 */

import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { ApiError } from '../../../api/client';
import { RestartSeedSection } from './RestartSeedSection';

const restartSeed = vi.fn<() => Promise<void>>();
let isAdmin = true;

vi.mock('../../../api/restart', () => ({ restartSeed: () => restartSeed() }));
vi.mock('../../../contexts/RoleContext', async (importOriginal) => ({
  ...(await importOriginal<Record<string, unknown>>()),
  useRole: () => ({ isAdmin, canWrite: true, loading: false }),
}));

async function openSection(): Promise<void> {
  render(<RestartSeedSection />);
  await userEvent.click(screen.getByRole('button', { name: /restart seed/i, expanded: false }));
}

describe('RestartSeedSection', () => {
  let reload: ReturnType<typeof vi.fn>;

  beforeEach(() => {
    isAdmin = true;
    reload = vi.fn();
    vi.stubGlobal('location', { ...window.location, reload });
  });

  afterEach(() => {
    restartSeed.mockReset();
    vi.unstubAllGlobals();
  });

  it('restarts after the confirmation and reloads once Seed is back', async () => {
    restartSeed.mockResolvedValue();
    await openSection();

    await userEvent.click(screen.getByTestId('restart-seed-open'));
    expect(screen.getByTestId('restart-seed-warning')).toBeTruthy();
    await userEvent.click(screen.getByTestId('restart-seed-confirm'));

    await vi.waitFor(() => expect(reload).toHaveBeenCalledTimes(1));
    expect(restartSeed).toHaveBeenCalledTimes(1);
  });

  it('does nothing when the confirmation is cancelled', async () => {
    await openSection();

    await userEvent.click(screen.getByTestId('restart-seed-open'));
    await userEvent.click(screen.getByRole('button', { name: /cancel/i }));

    expect(restartSeed).not.toHaveBeenCalled();
  });

  it('shows a refusal and does not reload', async () => {
    restartSeed.mockRejectedValue(
      new ApiError(403, { code: 'permission_denied', message: 'Administrators only.' }, {}),
    );
    await openSection();

    await userEvent.click(screen.getByTestId('restart-seed-open'));
    await userEvent.click(screen.getByTestId('restart-seed-confirm'));

    expect(await screen.findByText('Administrators only.')).toBeTruthy();
    expect(reload).not.toHaveBeenCalled();
  });

  it('tells a non-administrator it is admin-only', async () => {
    isAdmin = false;
    await openSection();

    expect(screen.getByTestId('restart-seed-admin-only')).toBeTruthy();
    expect(screen.queryByTestId('restart-seed-open')).toBeNull();
  });
});
