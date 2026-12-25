/**
 * The trial and a key from Settings (D-SEED-240): what is offered to whom, and
 * that a save asks for the restart it waits for.
 */
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError } from '../../../api/client';
import type { LicenseStatus } from '../../../contexts/LicenseContext';
import { LicenseChange } from './LicenseChange';

const post = vi.fn<(path: string, body: unknown) => Promise<unknown>>();
const refresh = vi.fn<() => Promise<void>>();
let isAdmin = true;

vi.mock('../../../api/client', async (importOriginal) => ({
  ...(await importOriginal<Record<string, unknown>>()),
  api: { post: (path: string, body: unknown) => post(path, body) },
}));
vi.mock('../../../contexts/RoleContext', () => ({ useRole: () => ({ isAdmin }) }));
vi.mock('../../../contexts/LicenseContext', () => ({ useLicense: () => ({ refresh }) }));

const free: LicenseStatus = {
  tier: 'Free',
  tierValue: 0,
  isTrialMode: false,
  canMintTokens: false,
  activated: false,
  features: [],
  trialAvailable: true,
};

describe('LicenseChange', () => {
  beforeEach(() => {
    isAdmin = true;
    post.mockReset();
    refresh.mockReset().mockResolvedValue();
  });

  it('sends the key without the spaces around it, then clears it', async () => {
    post.mockResolvedValue({ edition: 'Pro' });
    render(<LicenseChange status={free} />);
    expect(screen.getByTestId('license-save')).toBeDisabled();
    await userEvent.type(screen.getByLabelText('License key'), ' MSN1.a.b ');
    await userEvent.click(screen.getByTestId('license-save'));
    expect(post).toHaveBeenCalledWith('/api/v1/license/activate', { licenseKey: 'MSN1.a.b' });
    expect(refresh).toHaveBeenCalledOnce();
    expect(screen.getByLabelText('License key')).toHaveValue('');
  });

  it('asks before a key replaces a license that still works', async () => {
    const question =
      'This replaces your current license. Current edition: Pro. New edition: Starter.';
    post.mockRejectedValueOnce(
      new ApiError(409, { code: 'conflict', message: question, field: 'replace' }, null),
    );
    render(<LicenseChange status={{ ...free, tier: 'Pro', activated: true }} />);
    await userEvent.type(screen.getByLabelText('License key'), 'MSN1.a.b');
    await userEvent.click(screen.getByTestId('license-save'));
    expect(await screen.findByTestId('license-replace-dialog')).toHaveTextContent(question);
    expect(screen.queryByTestId('license-error')).toBeNull();
    expect(refresh).not.toHaveBeenCalled();
    expect(screen.getByLabelText('License key')).toHaveValue('MSN1.a.b');

    post.mockResolvedValue({ edition: 'Starter' });
    await userEvent.click(screen.getByTestId('license-replace'));
    expect(post).toHaveBeenLastCalledWith('/api/v1/license/activate', {
      licenseKey: 'MSN1.a.b',
      replace: true,
    });
    expect(refresh).toHaveBeenCalledOnce();
  });

  it('keeps a refused key and shows why', async () => {
    post.mockRejectedValue(
      new ApiError(
        400,
        { code: 'invalid_input', message: 'This is not a complete license key.' },
        null,
      ),
    );
    render(<LicenseChange status={free} />);
    await userEvent.type(screen.getByLabelText('License key'), 'MSN1.a');
    await userEvent.click(screen.getByTestId('license-save'));
    expect(await screen.findByTestId('license-error')).toHaveTextContent('not a complete');
    expect(screen.getByLabelText('License key')).toHaveValue('MSN1.a');
    expect(refresh).not.toHaveBeenCalled();
  });

  it.each<[string, LicenseStatus, boolean]>([
    ['on Free', free, true],
    ['on a license', { ...free, tier: 'Pro', activated: true, trialAvailable: false }, false],
    ['after a license ended', { ...free, reason: 'expired', trialAvailable: false }, false],
    ['with a saved trial', { ...free, restartFor: 'Trial' }, false],
  ])('offers the trial %s: %#', (_name, status, offered) => {
    render(<LicenseChange status={status} />);
    expect(screen.queryAllByTestId('license-trial')).toHaveLength(offered ? 1 : 0);
  });

  it('offers the restart a saved license waits for', () => {
    render(<LicenseChange status={{ ...free, restartFor: 'Pro' }} />);
    expect(screen.getByTestId('license-restart')).toHaveTextContent('Saved: Pro.');
    expect(screen.getByTestId('restart-seed-open')).toBeVisible();
  });

  it('tells anyone but an administrator who can change it', () => {
    isAdmin = false;
    render(<LicenseChange status={free} />);
    expect(screen.getByText(/only an administrator/i)).toBeVisible();
    expect(screen.queryByRole('button')).toBeNull();
  });
});
