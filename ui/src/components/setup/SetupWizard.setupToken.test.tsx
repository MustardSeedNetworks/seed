/**
 * SetupWizard.setupToken.test.tsx — the operator proves host access.
 *
 * The daemon never sends the setup token over HTTP; it writes it to a file on
 * its host. The wizard must show the exact command that reads it and where to
 * run it, refuse to submit without the token, and send exactly what the
 * operator pasted.
 */
import type { HostStep } from '@mustardseednetworks/auth-ui/hoststep';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import i18n from '../../i18n';
import { SetupWizard } from './SetupWizard';

const PASSWORD = 'Correct-Horse-9!';
const STEP: HostStep = {
  file: '/var/lib/seed/setup/setup-code',
  command: 'sudo -u seed cat /var/lib/seed/setup/setup-code',
  shell: 'posix',
};

let fetchMock: ReturnType<typeof vi.fn>;

beforeEach(async () => {
  await i18n.changeLanguage('en');
  fetchMock = vi.fn(async () => ({
    ok: true,
    status: 200,
    json: async () => ({ providers: [] }),
  }));
  vi.spyOn(globalThis, 'fetch').mockImplementation(fetchMock as unknown as typeof fetch);
});

afterEach(() => {
  vi.restoreAllMocks();
});

function renderWizard(step: HostStep = STEP): void {
  render(
    <SetupWizard
      onComplete={vi.fn()}
      onLogin={vi.fn(async () => ({ status: 'ok' }) as const)}
      status={{ needsSetup: true, defaultUsername: 'admin', setupCodeStep: step }}
    />,
  );
}

function setupCompleteBodies(): unknown[] {
  return fetchMock.mock.calls
    .filter(([url]) => String(url).endsWith('/api/v1/setup/complete'))
    .map(([, init]) => JSON.parse(String((init as RequestInit).body)));
}

describe('SetupWizard — setup token', () => {
  it('shows the exact host command, where to run it and why', () => {
    renderWizard();

    expect(screen.getByTestId('setup-code-step-command')).toHaveTextContent(STEP.command);
    expect(screen.getByTestId('setup-code-step-shell')).toHaveTextContent(
      'Run this in a terminal on the Seed host:',
    );
    expect(screen.getByTestId('setup-code-step')).toHaveTextContent(
      'Only someone who can act as an administrator on the Seed host can claim Seed',
    );
  });

  it('says PowerShell as administrator for a Windows host', () => {
    renderWizard({
      file: 'C:\\ProgramData\\Seed\\setup\\setup-code',
      command: "Get-Content -LiteralPath 'C:\\ProgramData\\Seed\\setup\\setup-code'",
      shell: 'powershell-admin',
    });

    expect(screen.getByTestId('setup-code-step-shell')).toHaveTextContent(
      'Run this in PowerShell as administrator on the Seed host:',
    );
  });

  it('copies the command without submitting the form', async () => {
    const user = userEvent.setup();
    renderWizard();

    await user.click(screen.getByTestId('setup-code-step-copy'));

    expect(setupCompleteBodies()).toHaveLength(0);
  });

  it('does not submit without the token', async () => {
    const user = userEvent.setup();
    renderWizard();

    await user.type(screen.getByLabelText('Password*'), PASSWORD);
    await user.type(screen.getByLabelText('Confirm Password*'), PASSWORD);
    await user.click(screen.getByRole('button', { name: 'Complete Setup' }));

    expect(screen.getByLabelText('Setup code*')).toBeInvalid();
    expect(setupCompleteBodies()).toHaveLength(0);
  });

  it('sends the pasted token with the password', async () => {
    const user = userEvent.setup();
    renderWizard();

    await user.type(screen.getByLabelText('Setup code*'), '  token-from-file  ');
    await user.type(screen.getByLabelText('Password*'), PASSWORD);
    await user.type(screen.getByLabelText('Confirm Password*'), PASSWORD);
    await user.click(screen.getByRole('button', { name: 'Complete Setup' }));

    await waitFor(() => {
      expect(setupCompleteBodies()).toEqual([
        { code: 'token-from-file', username: 'admin', password: PASSWORD },
      ]);
    });
  });
});
