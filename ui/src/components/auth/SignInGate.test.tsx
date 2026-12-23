/**
 * The auth gate over Seed's adapters: what a page load shows for each answer of
 * the daemon, sign-in by password, code, passkey and single sign-on, and both
 * recovery screens.
 */
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act, render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ProfileProvider } from '../../contexts/profileContext';
import i18n from '../../i18n';
import { useAuthStore } from '../../stores/authStore';
import { stubPasskeyBrowser } from '../../test/passkeyBrowser';
import './SignedOut';
import { SignInGate } from './SignInGate';

type Answer = Response | ((body: unknown) => Response | Promise<Response>);

/** The daemon: an answer per "METHOD path"; a path it does not know is a 404. */
let daemon: Record<string, Answer>;
const calls: { route: string; body: unknown }[] = [];

const json = (body: unknown, status = 200, headers = {}): Response =>
  Response.json(body, { status, headers });
const refused = (status: number, code: string, extra = {}): Response =>
  json({ code, message: `refused: ${code}`, ...extra }, status);

const sent = (route: string): unknown[] =>
  calls.filter((c) => c.route === route).map((c) => c.body);

let browser: ReturnType<typeof stubPasskeyBrowser>;

beforeEach(async () => {
  await i18n.changeLanguage('en');
  calls.length = 0;
  browser = stubPasskeyBrowser();
  useAuthStore.setState({ isAuthenticated: false, notice: null, ssoError: null });
  daemon = {
    'GET setup/status': () => json({ needsSetup: false }),
    'GET users/me': () => refused(401, 'unauthenticated'),
    'POST auth/refresh': () => refused(401, 'unauthenticated'),
    'GET sso/providers': () => json({ providers: [] }),
  };
  vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
    const route = `${init?.method ?? 'GET'} ${String(input).replace('/api/v1/', '')}`;
    const body: unknown = init?.body ? JSON.parse(String(init.body)) : undefined;
    calls.push({ route, body });
    init?.signal?.throwIfAborted();
    const answer = daemon[route] ?? refused(404, 'not_found');
    return typeof answer === 'function' ? answer(body) : answer.clone();
  });
});

afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  vi.useRealTimers();
});

const signedIn = () => json({ username: 'admin', role: 'admin', isActive: true });

function renderGate() {
  render(
    <SignInGate>
      <p data-testid="app">app</p>
    </SignInGate>,
  );
  return userEvent.setup();
}

async function submitPassword(user: ReturnType<typeof userEvent.setup>) {
  await user.type(await screen.findByTestId('login-username'), 'admin');
  await user.type(screen.getByTestId('login-password'), 'a-password');
  await user.click(screen.getByTestId('login-submit'));
}

describe('a page load', () => {
  it('opens the app on a live session', async () => {
    daemon['GET users/me'] = signedIn;
    renderGate();
    expect(await screen.findByTestId('app')).toBeVisible();
    expect(sent('POST auth/refresh')).toHaveLength(0);
  });

  it('renews a session whose access token lapsed instead of asking to sign in (#4407)', async () => {
    let renewed = false;
    daemon['GET users/me'] = () => (renewed ? signedIn() : refused(401, 'unauthenticated'));
    daemon['POST auth/refresh'] = () => {
      renewed = true;
      return json({ token: 'next' });
    };
    renderGate();
    expect(await screen.findByTestId('app')).toBeVisible();
    expect(sent('POST auth/refresh')).toHaveLength(1);
  });

  it('opens the app when another tab renewed the session first (#4407)', async () => {
    let reads = 0;
    daemon['GET users/me'] = () => (++reads > 1 ? signedIn() : refused(401, 'unauthenticated'));
    renderGate();
    expect(await screen.findByTestId('app')).toBeVisible();
  });

  it('asks a visitor with no session to sign in, and does not call it an expiry', async () => {
    renderGate();
    expect(await screen.findByTestId('login-title')).toHaveTextContent('Sign in');
    expect(screen.queryByRole('alert')).toBeNull();
    expect(screen.queryByTestId('login-notice')).toBeNull();
    expect(sent('POST auth/refresh')).toHaveLength(1);
  });

  it.each([
    ['is rate-limited', () => refused(429, 'rate_limited')],
    ['fails', () => refused(503, 'unavailable')],
    [
      'gets no answer',
      () => {
        throw new TypeError('Failed to fetch');
      },
    ],
  ])('offers another try, not sign-in, when the refresh %s', async (_, answer) => {
    daemon['POST auth/refresh'] = answer;
    const user = renderGate();
    const retry = await screen.findByTestId('auth-retry');
    expect(screen.queryByTestId('login-title')).toBeNull();
    daemon['GET users/me'] = signedIn;
    await user.click(retry);
    expect(await screen.findByTestId('app')).toBeVisible();
  });

  it('asks for nothing that needs a session until there is one', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const app = (
      <QueryClientProvider client={new QueryClient()}>
        <ProfileProvider>
          <SignInGate>
            <p data-testid="app">app</p>
          </SignInGate>
        </ProfileProvider>
      </QueryClientProvider>
    );
    render(app);
    await screen.findByTestId('login-title');
    // Longer than any retry or refetch used to wait.
    await vi.advanceTimersByTimeAsync(120_000);
    expect(calls.map((c) => c.route)).toEqual([
      'GET setup/status',
      'GET users/me',
      'POST auth/refresh',
      'GET users/me',
      'GET sso/providers',
    ]);

    act(() => useAuthStore.getState().markSignedIn());
    await waitFor(() => expect(sent('GET profiles')).toHaveLength(1));
  });

  it('says when Seed cannot be reached, and tries again', async () => {
    daemon['GET setup/status'] = () => {
      throw new TypeError('Failed to fetch');
    };
    const user = renderGate();
    expect(await screen.findByTestId('auth-unreachable')).toHaveTextContent('could not be reached');
    daemon['GET setup/status'] = () => json({ needsSetup: false });
    await user.click(screen.getByTestId('auth-retry'));
    expect(await screen.findByTestId('login-submit')).toBeVisible();
  });

  it('leaves the first-run address once setup is over', async () => {
    window.history.replaceState(null, '', '/setup');
    renderGate();
    await screen.findByTestId('login-submit');
    expect(window.location.pathname).toBe('/');
  });
});

describe('the end of a session', () => {
  it('returns to sign-in with the reason', async () => {
    daemon['GET users/me'] = signedIn;
    renderGate();
    await screen.findByTestId('app');
    daemon['GET users/me'] = () => refused(401, 'unauthenticated');
    useAuthStore.getState().expireSession();
    expect(await screen.findByTestId('login-notice')).toHaveTextContent('Your session expired.');
    expect(screen.queryByTestId('app')).toBeNull();
  });
});

describe('password sign-in', () => {
  it('opens the app', async () => {
    daemon['POST auth/login'] = () => {
      daemon['GET users/me'] = signedIn;
      return json({ token: 't' });
    };
    const user = renderGate();
    await submitPassword(user);
    expect(await screen.findByTestId('app')).toBeVisible();
    expect(sent('POST auth/login')).toEqual([{ username: 'admin', password: 'a-password' }]);
    expect(useAuthStore.getState().isAuthenticated).toBe(true);
  });

  it.each([
    ['a wrong password', refused(401, 'unauthenticated'), /username or password is wrong/],
    ['a paused address', refused(429, 'rate_limited', { retryAfter: 900 }), /in 15 minutes/],
    ['a short wait', refused(429, 'rate_limited', { retryAfter: 30 }), /in 30 seconds/],
    ['a server failure', refused(500, 'internal'), 'refused: internal'],
  ])('says why for %s and keeps the username', async (_, answer, text) => {
    daemon['POST auth/login'] = answer;
    const user = renderGate();
    await submitPassword(user);
    expect(await screen.findByTestId('login-action-error')).toHaveTextContent(text);
    expect(screen.getByTestId('login-username')).toHaveValue('admin');
  });

  it('gives up on a server that never answers', async () => {
    const deadline = new AbortController();
    vi.spyOn(AbortSignal, 'timeout').mockReturnValue(deadline.signal);
    daemon['POST auth/login'] = () => {
      // WebKit reports its own deadline as an AbortError.
      deadline.abort();
      throw new DOMException('Fetch is aborted', 'AbortError');
    };
    const user = renderGate();
    await submitPassword(user);
    expect(await screen.findByTestId('login-action-error')).toHaveTextContent('did not respond');
    expect(screen.getByTestId('login-submit')).toBeEnabled();
  });

  it('asks for the code when two-step sign-in is on, and never treats the password as enough', async () => {
    daemon['POST auth/login'] = json({ mfaRequired: true, mfaToken: 'once' });
    daemon['POST auth/login/totp'] = () => {
      daemon['GET users/me'] = signedIn;
      return json({ token: 't' });
    };
    const user = renderGate();
    await submitPassword(user);
    await user.type(await screen.findByTestId('mfa-code-input'), '123456');
    expect(useAuthStore.getState().isAuthenticated).toBe(false);
    await user.click(screen.getByTestId('mfa-submit'));
    expect(await screen.findByTestId('app')).toBeVisible();
    expect(sent('POST auth/login/totp')).toEqual([{ mfaToken: 'once', code: '123456' }]);
  });
});

describe('passkey sign-in', () => {
  const assertion = { id: 'pk', response: { signature: 's' } };

  beforeEach(() => {
    daemon['POST auth/webauthn/login/begin'] = json({ publicKey: { challenge: 'c' } });
  });

  it('signs in with the chosen passkey, naming no account', async () => {
    browser.get.mockResolvedValue(browser.credential(assertion));
    daemon['POST auth/webauthn/login/finish'] = () => {
      daemon['GET users/me'] = signedIn;
      return json({ token: 't' });
    };
    const user = renderGate();
    await user.click(await screen.findByTestId('login-passkey'));
    expect(await screen.findByTestId('app')).toBeVisible();
    expect(sent('POST auth/webauthn/login/finish')).toEqual([assertion]);
  });

  it.each([
    ['NotAllowedError', /prompt closed/],
    ['SecurityError', /need a host name.*server\.public_origin.*https:\/\/localhost/],
  ])('explains a %s from the browser', async (name, text) => {
    browser.get.mockRejectedValue(new DOMException('This is an invalid domain.', name));
    const user = renderGate();
    await user.click(await screen.findByTestId('login-passkey'));
    const error = await screen.findByTestId('login-action-error');
    expect(error).toHaveTextContent(text);
    expect(error).not.toHaveTextContent('invalid domain');
  });
});

describe('single sign-on', () => {
  it('offers each provider beside the passkey, and the refusal until the next attempt', async () => {
    daemon['GET sso/providers'] = json({ providers: [{ id: 'corp', displayName: 'Corp SSO' }] });
    daemon['POST auth/login'] = refused(401, 'unauthenticated');
    useAuthStore.setState({ ssoError: 'Your groups do not grant access.' });
    const user = renderGate();
    expect(await screen.findByTestId('login-sso-corp')).toHaveTextContent('Sign in with Corp SSO');
    expect(screen.getByTestId('login-passkey')).toBeVisible();
    expect(screen.getByTestId('login-sso-error')).toHaveTextContent('do not grant access');
    await submitPassword(user);
    await screen.findByTestId('login-action-error');
    expect(screen.queryByTestId('login-sso-error')).toBeNull();
  });
});

describe('recovery', () => {
  const triggerStep = { file: '/r/recover', command: 'sudo touch /r/recover', shell: 'posix' };
  const tokenStep = { file: '/r/token', command: 'sudo cat /r/token', shell: 'posix' };

  it('resets the password with the token from the host, in Spanish', async () => {
    await i18n.changeLanguage('es');
    daemon['GET recovery/status'] = json({ active: true, triggerStep, tokenStep });
    daemon['POST recovery/complete'] = refused(401, 'unauthenticated', { field: 'token' });
    const user = renderGate();
    await user.click(await screen.findByTestId('forgot-password'));
    expect(await screen.findByTestId('recovery-token-step')).toHaveTextContent('sudo cat /r/token');
    await user.type(screen.getByTestId('recovery-token'), 'WRONG');
    await user.type(screen.getByTestId('recovery-password'), 'a-long-passphrase');
    await user.click(screen.getByTestId('recovery-submit'));
    expect(await screen.findByText(/Ese token es incorrecto/)).toBeVisible();
    daemon['POST recovery/complete'] = json({ success: true });
    await user.click(screen.getByTestId('recovery-submit'));
    expect(await screen.findByTestId('recovery-done')).toBeVisible();
    // A refused token is not an expired session, so nothing tries to renew one.
    expect(sent('POST auth/refresh')).toHaveLength(1);
    await user.click(screen.getByTestId('recovery-sign-in'));
    expect(await screen.findByTestId('login-submit')).toBeVisible();
  });

  it('resets it with a passkey from the recovery page', async () => {
    daemon['GET recovery/status'] = json({ active: false, triggerStep });
    daemon['POST recovery/passkey/begin'] = json({ publicKey: { challenge: 'c' } });
    daemon['POST recovery/passkey/finish'] = json({
      grant: 'g1',
      expiresAt: new Date(Date.now() + 300_000).toISOString(),
    });
    daemon['POST recovery/passkey/complete'] = () => new Response(null, { status: 204 });
    browser.get.mockResolvedValue(browser.credential({ id: 'pk', response: { signature: 's' } }));
    const user = renderGate();
    await user.click(await screen.findByTestId('forgot-password'));
    await user.click(await screen.findByTestId('recovery-use-passkey'));
    await user.click(await screen.findByTestId('passkey-recovery-start'));
    await user.type(await screen.findByTestId('passkey-recovery-password'), 'a-long-passphrase');
    await user.click(screen.getByTestId('passkey-recovery-submit'));
    expect(await screen.findByTestId('passkey-recovery-done')).toBeVisible();
    expect(sent('POST recovery/passkey/complete')).toEqual([
      { grant: 'g1', password: 'a-long-passphrase' },
    ]);
    await waitFor(() => expect(sent('GET auth/csrf')).toHaveLength(0));
  });
});
