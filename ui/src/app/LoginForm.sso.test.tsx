/**
 * LoginForm single sign-on buttons (msn-owner-decisions §33): one per provider
 * the server lists, labelled with its display name, starting the handshake for
 * that provider's ID.
 */

import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';

import { LoginForm } from './LoginForm';

function stubFetch(providers: { id: string; displayName: string }[]): void {
  vi.stubGlobal(
    'fetch',
    vi.fn(() =>
      Promise.resolve({
        ok: true,
        json: () => Promise.resolve({ active: false, providers }),
      } as Response),
    ),
  );
}

function renderForm(): void {
  render(<LoginForm onLogin={vi.fn()} onSecondFactor={vi.fn()} isLoading={false} error={null} />);
}

afterEach(() => {
  vi.unstubAllGlobals();
});

describe('LoginForm single sign-on', () => {
  it('offers one button per listed provider', async () => {
    stubFetch([
      { id: 'corp', displayName: 'Corp SSO' },
      { id: 'lab', displayName: '' },
    ]);
    renderForm();

    expect(await screen.findByTestId('login-sso-corp')).toHaveTextContent('Sign in with Corp SSO');
    expect(screen.getByTestId('login-sso-lab')).toHaveTextContent('Sign in with lab');
  });

  it('offers none when the server lists none', async () => {
    stubFetch([]);
    renderForm();

    await screen.findByTestId('login-submit');
    expect(screen.queryByTestId(/login-sso-/)).not.toBeInTheDocument();
  });

  it('keeps the refusal across a remount until a sign-in is tried', async () => {
    // The redirect is read once per page load, so this test loads the module
    // afresh with the URL the callback sends the browser to.
    vi.resetModules();
    window.history.replaceState({}, '', '/?sso_error=Your%20groups%20do%20not%20grant%20access.');
    const { LoginForm: FreshLoginForm } = await import('./LoginForm');
    stubFetch([]);
    const first = render(
      <FreshLoginForm onLogin={vi.fn()} onSecondFactor={vi.fn()} isLoading={false} error={null} />,
    );
    expect(await screen.findByTestId('login-action-error')).toHaveTextContent(
      'Your groups do not grant access.',
    );
    expect(window.location.search).toBe('');
    first.unmount();

    const onLogin = vi.fn(() => Promise.resolve({ status: 'ok' as const }));
    render(
      <FreshLoginForm onLogin={onLogin} onSecondFactor={vi.fn()} isLoading={false} error={null} />,
    );
    expect(await screen.findByTestId('login-action-error')).toHaveTextContent(
      'Your groups do not grant access.',
    );

    await userEvent.type(screen.getByLabelText(/user/i), 'admin');
    await userEvent.type(screen.getByLabelText(/password/i), 'hunter2hunter2');
    await userEvent.click(screen.getByTestId('login-submit'));
    expect(onLogin).toHaveBeenCalled();
    expect(screen.queryByTestId('login-action-error')).not.toBeInTheDocument();
  });
});
