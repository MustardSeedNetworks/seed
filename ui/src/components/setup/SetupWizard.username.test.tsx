/**
 * SetupWizard.username.test.tsx — the operator names the admin.
 *
 * The wizard offers the configured name, lets the operator replace it, sends
 * the chosen name with the password and signs in with it. A name the server
 * would refuse is caught before anything is sent.
 */
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, type Mock, vi } from 'vitest';
import i18n from '../../i18n';
import { SetupWizard } from './SetupWizard';

const PASSWORD = 'Correct-Horse-9!';

let fetchMock: ReturnType<typeof vi.fn>;
let onLogin: Mock<(username: string, password: string) => Promise<{ status: 'ok' }>>;

beforeEach(async () => {
  await i18n.changeLanguage('en');
  fetchMock = vi.fn(async () => ({
    ok: true,
    status: 200,
    json: async () => ({ providers: [] }),
  }));
  vi.spyOn(globalThis, 'fetch').mockImplementation(fetchMock as unknown as typeof fetch);
  onLogin = vi.fn(async (_username: string, _password: string) => ({ status: 'ok' }) as const);
});

afterEach(() => {
  vi.restoreAllMocks();
});

function renderWizard(): void {
  render(
    <SetupWizard
      onComplete={vi.fn()}
      onLogin={onLogin}
      status={{
        needsSetup: true,
        defaultUsername: 'admin',
        setupCodeStep: { file: '/f', command: 'sudo cat /f', shell: 'posix' },
      }}
    />,
  );
}

function setupCompleteBodies(): unknown[] {
  return fetchMock.mock.calls
    .filter(([url]) => String(url).endsWith('/api/v1/setup/complete'))
    .map(([, init]) => JSON.parse(String((init as RequestInit).body)));
}

async function fillAndSubmit(username: string): Promise<void> {
  const user = userEvent.setup();
  await user.type(screen.getByLabelText('Setup code*'), 'code');
  await user.clear(screen.getByTestId('setup-username'));
  await user.type(screen.getByTestId('setup-username'), username);
  await user.type(screen.getByLabelText('Password*'), PASSWORD);
  await user.type(screen.getByLabelText('Confirm Password*'), PASSWORD);
  await user.click(screen.getByRole('button', { name: 'Complete Setup' }));
}

describe('SetupWizard — username', () => {
  it('offers the configured name', () => {
    renderWizard();

    expect(screen.getByTestId('setup-username')).toHaveValue('admin');
  });

  it('sends the chosen name and signs in with it', async () => {
    renderWizard();

    await fillAndSubmit('netops');

    await waitFor(() => {
      expect(setupCompleteBodies()).toEqual([
        { code: 'code', username: 'netops', password: PASSWORD },
      ]);
    });
    expect(onLogin).toHaveBeenCalledWith('netops', PASSWORD);
  });

  it.each(['x', 'ops@example.com', 'opé'])('accepts %j, as the server does', async (username) => {
    renderWizard();

    await fillAndSubmit(username);

    await waitFor(() => {
      expect(setupCompleteBodies()).toEqual([{ code: 'code', username, password: PASSWORD }]);
    });
  });

  it.each([
    ['net ops', 'Username cannot contain spaces or control characters'],
    ['a'.repeat(65), 'Username must be at most 64 characters'],
  ])('refuses %j before sending', async (username, message) => {
    renderWizard();

    await fillAndSubmit(username);

    expect(await screen.findByText(message)).toBeInTheDocument();
    expect(setupCompleteBodies()).toHaveLength(0);
  });
});
