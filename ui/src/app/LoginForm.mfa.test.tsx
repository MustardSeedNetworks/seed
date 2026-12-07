/**
 * LoginForm second-factor tests (seed#2391).
 *
 * A user who enrolled TOTP from the Security page could not get back in: the
 * login answered 200 with `mfaRequired` and no access token, and the form had
 * nowhere to go — `mfaRequired` and `mfaToken` appeared only in the generated
 * type, read by nothing. useAuth then marked the session authenticated with an
 * empty token, so the app looked logged in and every request failed.
 */

import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import type { LoginOutcome, SecondFactorOutcome } from '../hooks/useAuth';
import { LoginForm } from './LoginForm';

// The form probes recovery status and SSO providers on mount; neither is what
// these tests are about.
beforeEach(() => {
  vi.stubGlobal(
    'fetch',
    vi.fn(() =>
      Promise.resolve({
        ok: true,
        json: () => Promise.resolve({ active: false, providers: [] }),
      } as Response),
    ),
  );
});

function renderForm(
  onLogin: (u: string, p: string) => Promise<LoginOutcome>,
  onSecondFactor: (t: string, c: string) => Promise<SecondFactorOutcome>,
): void {
  render(
    <LoginForm onLogin={onLogin} onSecondFactor={onSecondFactor} isLoading={false} error={null} />,
  );
}

async function submitPassword(): Promise<void> {
  await userEvent.type(screen.getByLabelText(/user/i), 'admin');
  await userEvent.type(screen.getByLabelText(/password/i), 'hunter2hunter2');
  await userEvent.click(screen.getByRole('button', { name: /log ?in|sign ?in/i }));
}

describe('LoginForm second factor', () => {
  it('asks for a code when the login reports one is required', async () => {
    const onLogin = vi.fn(
      async (): Promise<LoginOutcome> => ({
        status: 'mfa-required',
        mfaToken: 'mfa-token-1',
        username: 'admin',
      }),
    );
    const onSecondFactor = vi.fn(async (): Promise<SecondFactorOutcome> => ({ status: 'ok' }));

    renderForm(onLogin, onSecondFactor);
    await submitPassword();

    expect(await screen.findByTestId('mfa-code-input')).toBeInTheDocument();
  });

  it('exchanges the code with the mfaToken it was given', async () => {
    const onLogin = vi.fn(
      async (): Promise<LoginOutcome> => ({
        status: 'mfa-required',
        mfaToken: 'mfa-token-1',
        username: 'admin',
      }),
    );
    const onSecondFactor = vi.fn(async (): Promise<SecondFactorOutcome> => ({ status: 'ok' }));

    renderForm(onLogin, onSecondFactor);
    await submitPassword();

    await userEvent.type(await screen.findByTestId('mfa-code-input'), '123456');
    await userEvent.click(screen.getByTestId('mfa-submit'));

    await waitFor(() => {
      expect(onSecondFactor).toHaveBeenCalledWith('mfa-token-1', '123456');
    });
  });

  it('stays on the password step when no second factor is required', async () => {
    const onLogin = vi.fn(async (): Promise<LoginOutcome> => ({ status: 'ok' }));
    const onSecondFactor = vi.fn(async (): Promise<SecondFactorOutcome> => ({ status: 'ok' }));

    renderForm(onLogin, onSecondFactor);
    await submitPassword();

    await waitFor(() => expect(onLogin).toHaveBeenCalled());
    expect(screen.queryByTestId('mfa-code-input')).not.toBeInTheDocument();
  });
});

describe('LoginForm failures', () => {
  const lockout = {
    code: 'rate_limited',
    message: 'Too many failed sign-ins.',
    hint: 'Try again in 15 minutes.',
    requestId: 'REQ-LOCK',
  };

  it('renders the server message, hint and request id and keeps them until the input changes', async () => {
    const onLogin = vi.fn(
      async (): Promise<LoginOutcome> => ({
        status: 'error',
        reason: 'rate-limited',
        error: lockout,
      }),
    );
    const { rerender } = render(
      <LoginForm onLogin={onLogin} onSecondFactor={vi.fn()} isLoading={false} error={null} />,
    );
    await submitPassword();

    const box = await screen.findByTestId('login-action-error');
    expect(box).toHaveTextContent('Too many failed sign-ins.');
    expect(box).toHaveTextContent('Try again in 15 minutes.');
    expect(box).toHaveTextContent('REQ-LOCK');

    rerender(
      <LoginForm onLogin={onLogin} onSecondFactor={vi.fn()} isLoading={false} error={null} />,
    );
    expect(screen.getByTestId('login-action-error')).toHaveTextContent('REQ-LOCK');

    await userEvent.type(screen.getByLabelText(/password/i), 'x');
    expect(screen.queryByTestId('login-action-error')).not.toBeInTheDocument();
  });

  it('renders a rejected verification code with its hint', async () => {
    const onLogin = vi.fn(
      async (): Promise<LoginOutcome> => ({
        status: 'mfa-required',
        mfaToken: 'mfa-token-1',
        username: 'admin',
      }),
    );
    const onSecondFactor = vi.fn(
      async (): Promise<SecondFactorOutcome> => ({
        status: 'error',
        reason: 'invalid-credentials',
        error: { message: 'Code not accepted.', hint: 'Use the current code.', requestId: 'REQ-2' },
      }),
    );
    renderForm(onLogin, onSecondFactor);
    await submitPassword();
    await userEvent.type(await screen.findByTestId('mfa-code-input'), '123456');
    await userEvent.click(screen.getByTestId('mfa-submit'));

    const box = await screen.findByTestId('login-action-error');
    expect(box).toHaveTextContent('Code not accepted.');
    expect(box).toHaveTextContent('Use the current code.');
    expect(box).toHaveTextContent('REQ-2');
    await userEvent.type(screen.getByTestId('mfa-code-input'), '{Backspace}');
    expect(screen.queryByTestId('login-action-error')).not.toBeInTheDocument();
  });
});
