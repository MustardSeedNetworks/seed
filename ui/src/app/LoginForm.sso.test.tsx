/**
 * LoginForm single sign-on buttons (msn-owner-decisions §33): one per provider
 * the server lists, labelled with its display name, starting the handshake for
 * that provider's ID.
 */

import { render, screen } from '@testing-library/react';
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
});
