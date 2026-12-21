/**
 * LoginForm recovery tests (#4164).
 *
 * The login page reads recovery status and validates its host steps: a forgotten
 * password leads to the command that creates the trigger file, an outstanding
 * token opens the recovery page on its own, and a step the page cannot show
 * whole is dropped rather than half-shown.
 */

import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import i18n from '../i18n';
import { LoginForm } from './LoginForm';

const TRIGGER = {
  file: '/var/lib/seed/recovery/recover',
  command: 'sudo -u seed touch /var/lib/seed/recovery/recover',
  shell: 'posix',
};
const TOKEN = {
  file: '/var/lib/seed/recovery/recovery-token',
  command: 'sudo -u seed cat /var/lib/seed/recovery/recovery-token',
  shell: 'posix',
};

function stubRecoveryStatus(status: unknown): void {
  vi.stubGlobal(
    'fetch',
    vi.fn((url: string) =>
      Promise.resolve({
        ok: true,
        json: () =>
          Promise.resolve(String(url).endsWith('/recovery/status') ? status : { providers: [] }),
      } as Response),
    ),
  );
}

function renderForm(): void {
  render(<LoginForm onLogin={vi.fn()} onSecondFactor={vi.fn()} isLoading={false} error={null} />);
}

beforeEach(async () => {
  await i18n.changeLanguage('en');
});

describe('LoginForm recovery', () => {
  it('leads a forgotten password to passkey recovery, then the trigger command', async () => {
    stubRecoveryStatus({ active: false, triggerStep: TRIGGER });
    renderForm();

    await userEvent.click(await screen.findByTestId('forgot-password'));
    expect(screen.getByTestId('passkey-recovery')).toBeInTheDocument();

    await userEvent.click(screen.getByTestId('passkey-recovery-use-file'));
    expect(screen.getByTestId('recovery-trigger-step-command')).toHaveTextContent(TRIGGER.command);
    expect(screen.getByTestId('recovery-reload')).toBeInTheDocument();
  });

  it('returns from passkey recovery to sign-in', async () => {
    stubRecoveryStatus({ active: false, triggerStep: TRIGGER });
    renderForm();

    await userEvent.click(await screen.findByTestId('forgot-password'));
    await userEvent.click(screen.getByTestId('passkey-recovery-cancel'));
    expect(screen.getByTestId('forgot-password')).toBeInTheDocument();
  });

  it('opens the recovery page on its own while a token is waiting', async () => {
    stubRecoveryStatus({
      active: true,
      expiresAt: new Date(Date.now() + 600_000).toISOString(),
      triggerStep: TRIGGER,
      tokenStep: TOKEN,
    });
    renderForm();

    expect(await screen.findByTestId('recovery-token-step-command')).toHaveTextContent(
      TOKEN.command,
    );
    expect(screen.getByText(/Time remaining/)).toHaveTextContent(/^Time remaining: (10:00|9:5\d)$/);
  });

  it.each([
    { name: 'recovery unavailable', status: { active: false } },
    {
      name: 'a step with an unknown shell',
      status: { active: false, triggerStep: { ...TRIGGER, shell: 'cmd' } },
    },
    {
      name: 'a step without a command',
      status: { active: false, triggerStep: { ...TRIGGER, command: '' } },
    },
  ])('offers passkey recovery but no recovery file for $name', async ({ status }) => {
    stubRecoveryStatus(status);
    renderForm();

    expect(await screen.findByTestId('login-submit')).toBeInTheDocument();
    // Let the status fetch settle before asserting the file link stayed away.
    await new Promise((resolve) => setTimeout(resolve, 0));
    await userEvent.click(screen.getByTestId('forgot-password'));
    expect(screen.getByTestId('passkey-recovery')).toBeInTheDocument();
    expect(screen.queryByTestId('passkey-recovery-use-file')).toBeNull();
  });
});
