/**
 * SetupPage.test.tsx — Seed's adapter for the shared first-run wizard.
 *
 * The claim carries the update choice and then signs in; a refused password
 * returns to its field; a claim that leaves no session ends setup for the
 * sign-in form; a status the daemon refuses shows its reason with Retry; the
 * interface approval trades the password for a step-up grant and sends it with
 * the interface Seed uses; and the copy is real in both locales.
 */
import type { SetupCompleteRequest } from '@mustardseednetworks/auth-ui/firstrun';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import i18n from '../../i18n';

interface Posted {
  path: string;
  body: unknown;
  headers: HeadersInit | undefined;
}

let approved = false;
let stepUpRefusal: unknown = null;
const posted: Posted[] = [];
const signIns: unknown[] = [];
const completes: SetupCompleteRequest[] = [];
let completeAnswer: Response;
let statusAnswer: () => Response;
let signInRefusal: unknown = null;

vi.mock('../../api/client', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../api/client')>();
  return {
    ...actual,
    api: {
      get: async (path: string): Promise<unknown> => {
        if (path === '/api/v1/interfaces') {
          return {
            currentInterface: 'eth0',
            ethernet: [{ name: 'eth0', approved }],
            wifi: [],
          };
        }
        if (path === '/api/v1/lifecycle/feed') {
          return { choice: 'off' };
        }
        throw new Error(`unexpected GET ${path}`);
      },
      post: async (path: string, body: unknown, init?: RequestInit): Promise<unknown> => {
        if (path === '/api/v1/auth/login') {
          signIns.push(body);
          if (signInRefusal) {
            throw signInRefusal;
          }
          return { token: 'token-1' };
        }
        posted.push({ path, body, headers: init?.headers });
        if (path === '/api/v1/auth/step-up') {
          if (stepUpRefusal) {
            throw stepUpRefusal;
          }
          return { token: 'grant-1', expiresAt: '2026-12-20T12:00:00Z' };
        }
        if (path === '/api/v1/interfaces/approvals') {
          approved = true;
        }
        if (path === '/api/v1/auth/totp/setup') {
          return {
            secret: 'JBSWY3DPEHPK3PXP',
            provisioningUri: 'otpauth://totp/Seed:admin?secret=JBSWY3DPEHPK3PXP',
            qrCodePngBase64: 'iVBORw0KGgo=',
          };
        }
        return {};
      },
    },
  };
});

const { SetupPage } = await import('./SetupPage');
const { useAuthStore } = await import('../../stores/authStore');

function json(body: unknown, status = 200): Response {
  return Response.json(body, { status });
}

const PENDING = {
  needsSetup: true,
  defaultUsername: 'admin',
  setupCodeStep: { file: '/var/lib/seed/setup/setup-code', command: 'sudo cat x', shell: 'posix' },
  defaultUpdates: 'on',
};

function renderPage() {
  const onDone = vi.fn();
  render(<SetupPage onDone={onDone} />);
  return { onDone };
}

async function claim(user: ReturnType<typeof userEvent.setup>, updates: 'on' | 'off') {
  await user.type(await screen.findByTestId('setup-token'), 'ABCDE-FGHJK');
  await user.type(screen.getByTestId('setup-password'), 'Correct-Horse-Battery-9');
  await user.click(screen.getByTestId('setup-account-continue'));
  await user.click(await screen.findByTestId(`setup-updates-${updates}`));
  await user.click(screen.getByTestId('setup-submit'));
}

beforeEach(async () => {
  await i18n.changeLanguage('en');
  approved = false;
  stepUpRefusal = null;
  signInRefusal = null;
  posted.length = 0;
  signIns.length = 0;
  completes.length = 0;
  completeAnswer = json({ status: 'success' });
  statusAnswer = () => json(PENDING);
  vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
    const url = String(input);
    if (url.endsWith('/api/v1/setup/status')) {
      return statusAnswer();
    }
    if (url.endsWith('/api/v1/setup/complete')) {
      completes.push(JSON.parse(String(init?.body)) as SetupCompleteRequest);
      return completeAnswer;
    }
    throw new Error(`unexpected fetch ${url}`);
  });
});

afterEach(async () => {
  vi.restoreAllMocks();
  await i18n.changeLanguage('en');
});

describe('SetupPage', () => {
  it('claims with the update choice, signs in, and walks the steps to the end', async () => {
    const user = userEvent.setup();
    const { onDone } = renderPage();

    expect(await screen.findByTestId('setup-username')).toHaveValue('admin');
    await claim(user, 'off');

    await waitFor(() =>
      expect(completes).toEqual([
        {
          code: 'ABCDE-FGHJK',
          username: 'admin',
          password: 'Correct-Horse-Battery-9',
          updates: 'off',
        },
      ]),
    );
    expect(signIns).toEqual([{ username: 'admin', password: 'Correct-Horse-Battery-9' }]);
    expect(useAuthStore.getState().isAuthenticated).toBe(true);

    await user.click(await screen.findByTestId('setup-secure-skip'));
    expect(await screen.findByTestId('setup-readiness-item')).toHaveAttribute(
      'data-state',
      'approve',
    );
    await user.click(screen.getByTestId('setup-readiness-continue'));
    await user.click(await screen.findByTestId('setup-snmp-skip'));
    // The feed is already answered, so the EoX step moves straight on.
    await waitFor(() => expect(onDone).toHaveBeenCalled());
  });

  it('returns a refused password to its field on the account step', async () => {
    completeAnswer = json(
      {
        code: 'invalid_input',
        message: 'This password is too easy to guess.',
        field: 'password',
      },
      400,
    );
    const user = userEvent.setup();
    renderPage();

    await claim(user, 'on');

    expect(await screen.findByText('This password is too easy to guess.')).toBeInTheDocument();
    expect(screen.getByTestId('setup-password')).toBeInTheDocument();
    expect(signIns).toEqual([]);
  });

  it('ends setup for the sign-in form when the claim leaves no session', async () => {
    const user = userEvent.setup();
    signInRefusal = new Error('refused');
    const { onDone } = renderPage();

    await claim(user, 'on');

    await waitFor(() => expect(onDone).toHaveBeenCalledTimes(1));
    expect(screen.queryByTestId('setup-secure-skip')).not.toBeInTheDocument();
  });

  it("shows the daemon's reason and next step when setup cannot be offered, with Retry", async () => {
    statusAnswer = () =>
      json(
        {
          code: 'unavailable',
          message: 'Setup is unavailable: the service could not write the one-time setup code.',
          hint: 'Run `seed setup --generate-password`.',
        },
        503,
      );
    const user = userEvent.setup();
    renderPage();

    const shown = await screen.findByTestId('setup-status-error');
    expect(shown).toHaveTextContent('could not write the one-time setup code');
    expect(shown).toHaveTextContent('seed setup --generate-password');

    statusAnswer = () => json(PENDING);
    await user.click(screen.getByTestId('setup-retry'));
    expect(await screen.findByTestId('setup-token')).toBeInTheDocument();
  });

  it('steps up with the claimed password and enrols an authenticator app with the QR code the daemon rendered', async () => {
    const user = userEvent.setup();
    renderPage();
    await claim(user, 'on');

    await user.click(await screen.findByTestId('setup-totp-start'));
    expect(await screen.findByTestId('setup-totp-secret')).toHaveTextContent('JBSWY3DPEHPK3PXP');
    expect(screen.getByTestId('setup-totp-qr')).toHaveAttribute(
      'src',
      'data:image/png;base64,iVBORw0KGgo=',
    );
    await user.type(screen.getByTestId('setup-totp-code'), '123456');
    await user.click(screen.getByTestId('setup-totp-confirm'));

    expect(await screen.findByTestId('setup-secure-continue')).toBeInTheDocument();
    expect(posted.map((p) => [p.path, p.body, p.headers])).toEqual([
      ['/api/v1/auth/step-up', { password: 'Correct-Horse-Battery-9' }, undefined],
      ['/api/v1/auth/totp/setup', {}, { 'X-Seed-Step-Up': 'grant-1' }],
      ['/api/v1/auth/totp/verify', { code: '123456' }, undefined],
    ]);
  });

  it('approves the interface Seed uses with a step-up grant', async () => {
    const user = userEvent.setup();
    renderPage();
    await claim(user, 'on');
    await user.click(await screen.findByTestId('setup-secure-skip'));

    await user.click(await screen.findByTestId('setup-readiness-approve'));
    await user.type(screen.getByTestId('setup-readiness-password'), 'Correct-Horse-Battery-9');
    await user.click(screen.getByTestId('setup-readiness-approve-submit'));

    await waitFor(() =>
      expect(screen.getByTestId('setup-readiness-item')).toHaveAttribute('data-state', 'ready'),
    );
    expect(posted).toEqual([
      {
        path: '/api/v1/auth/step-up',
        body: { password: 'Correct-Horse-Battery-9' },
        headers: undefined,
      },
      {
        path: '/api/v1/interfaces/approvals',
        body: { name: 'eth0' },
        headers: { 'X-Seed-Step-Up': 'grant-1' },
      },
    ]);
  });

  it('keeps a wrong step-up password on its field and approves nothing', async () => {
    const { ApiError } = await import('../../api/client');
    stepUpRefusal = new ApiError(
      403,
      { code: 'permission_denied', message: 'The password is not correct.', field: 'password' },
      null,
    );
    const user = userEvent.setup();
    renderPage();
    await claim(user, 'on');
    await user.click(await screen.findByTestId('setup-secure-skip'));

    await user.click(await screen.findByTestId('setup-readiness-approve'));
    await user.type(screen.getByTestId('setup-readiness-password'), 'wrong-password-123');
    await user.click(screen.getByTestId('setup-readiness-approve-submit'));

    expect(await screen.findByText('The password is not correct.')).toBeInTheDocument();
    expect(screen.queryByTestId('setup-step-error')).not.toBeInTheDocument();
    expect(posted.map((p) => p.path)).toEqual(['/api/v1/auth/step-up']);
  });

  it('renders Spanish under es, with no English left behind', async () => {
    await i18n.changeLanguage('es');
    renderPage();

    expect(await screen.findByText('Bienvenido a Seed')).toBeInTheDocument();
    expect(await screen.findByTestId('setup-step-heading')).toHaveTextContent(
      'Cree la cuenta de administrador',
    );
    expect(screen.queryByText(/Create the admin account|Welcome to Seed|Continue/)).toBeNull();
  });
});
