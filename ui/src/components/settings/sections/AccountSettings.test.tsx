/**
 * Settings > Account over Seed's adapter: which changes send a step-up, what a
 * password change does to this browser, and what an account single sign-on
 * created is offered.
 */
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { useAuthStore } from '../../../stores/authStore';
import { stubPasskeyBrowser } from '../../../test/passkeyBrowser';
import { AccountSettings } from './AccountSettings';

const recheck = vi.fn();
vi.mock('@mustardseednetworks/auth-ui/signin', () => ({ useAuthGate: () => ({ recheck }) }));
const role = vi.hoisted(() => ({ canWrite: true }));
vi.mock('../../../contexts/RoleContext', () => ({ useRole: () => role }));
const onTokensRevoked = vi.fn();

const STEP_UP = 'X-Seed-Step-Up';
const PASSKEY = { id: 'pk/1', name: 'Laptop', createdAt: '2026-01-01T00:00:00Z' };

let daemon: Record<string, (body: unknown, headers: Headers) => Response>;
const calls: { route: string; body: unknown; stepUp: string | null }[] = [];

const json = (body: unknown, status = 200): Response => Response.json(body, { status });
const sent = (route: string) =>
  calls.filter((c) => c.route === route).map(({ body, stepUp }) => ({ body, stepUp }));

let browser: ReturnType<typeof stubPasskeyBrowser>;

beforeEach(() => {
  calls.length = 0;
  browser = stubPasskeyBrowser();
  recheck.mockReset();
  onTokensRevoked.mockReset();
  role.canWrite = true;
  useAuthStore.setState({ isAuthenticated: true, notice: null });
  let totpEnabled = false;
  daemon = {
    'GET auth/step-up/method': () => json({ method: 'password' }),
    'GET auth/csrf': () => json({ token: 'csrf' }),
    'GET auth/mfa/status': () => json({ totpEnabled }),
    'GET tokens': () => json([]),
    'GET auth/webauthn/credentials': () => json([PASSKEY]),
    'POST auth/step-up': (body) =>
      (body as { password: string }).password === 'right'
        ? json({ token: 'grant', expiresAt: '2030-01-01T00:00:00Z' })
        : json({ code: 'permission_denied', message: 'Wrong.', field: 'password' }, 403),
    'POST auth/totp/setup': () =>
      json({ secret: 'JBSWY3DP', provisioningUri: 'otpauth://x', qrCodePngBase64: 'iVBOR' }),
    'POST auth/totp/verify': () => {
      totpEnabled = true;
      return json({});
    },
    'POST auth/totp/disable': () => {
      totpEnabled = false;
      return json({});
    },
    'POST auth/webauthn/register/begin': () => json({ publicKey: { challenge: 'c' } }),
    'POST auth/webauthn/register/finish': () => json({}),
    'DELETE auth/webauthn/credentials/pk%2F1': () => new Response(null, { status: 204 }),
    'POST auth/webauthn/credentials/pk%2F1/rename': () => new Response(null, { status: 204 }),
  };
  vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
    const route = `${init?.method ?? 'GET'} ${String(input).replace('/api/v1/', '')}`;
    const headers = new Headers(init?.headers);
    const body: unknown = init?.body ? JSON.parse(String(init.body)) : undefined;
    calls.push({ route, body, stepUp: headers.get(STEP_UP) });
    return daemon[route]?.(body, headers) ?? json({ code: 'not_found', message: route }, 404);
  });
});

afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

async function open(testId: string, password?: string) {
  const user = userEvent.setup();
  await user.click(await screen.findByTestId(testId));
  if (password !== undefined) {
    await user.type(screen.getByTestId('account-current-password'), password);
  }
  return user;
}

describe('a local account', () => {
  it('sets up and removes an authenticator app, each behind a step-up', async () => {
    render(<AccountSettings onTokensRevoked={onTokensRevoked} />);
    const user = await open('mfa-setup-totp', 'right');
    await user.click(screen.getByTestId('account-confirm'));
    expect(await screen.findByTestId('mfa-totp-secret')).toHaveTextContent('JBSWY3DP');
    expect(screen.getByTestId('mfa-totp-qr')).toHaveAttribute('src', 'data:image/png;base64,iVBOR');
    await user.type(screen.getByTestId('mfa-totp-code'), '123456');
    await user.click(screen.getByTestId('account-confirm'));
    expect(await screen.findByTestId('account-success')).toHaveTextContent('turned on');

    await user.click(await screen.findByTestId('mfa-disable-totp'));
    await user.type(screen.getByTestId('account-current-password'), 'right');
    await user.type(screen.getByTestId('mfa-totp-code'), '654321');
    await user.click(screen.getByTestId('account-confirm'));
    await waitFor(() =>
      expect(screen.getByTestId('account-success')).toHaveTextContent('app removed'),
    );
    expect(sent('POST auth/totp/setup')).toEqual([{ body: {}, stepUp: 'grant' }]);
    expect(sent('POST auth/totp/disable')).toEqual([{ body: { code: '654321' }, stepUp: 'grant' }]);
  });

  it('offers setup again when the stored secret no longer works', async () => {
    daemon['GET auth/mfa/status'] = () => json({ totpEnabled: true, totpNeedsSetup: true });
    render(<AccountSettings onTokensRevoked={onTokensRevoked} />);
    expect(await screen.findByTestId('mfa-setup-totp')).toBeInTheDocument();
  });

  it('keeps a wrong password on its field and changes nothing', async () => {
    render(<AccountSettings onTokensRevoked={onTokensRevoked} />);
    const user = await open('mfa-setup-totp', 'wrong');
    await user.click(screen.getByTestId('account-confirm'));
    expect(await screen.findByText(/current password is wrong/)).toBeVisible();
    expect(sent('POST auth/totp/setup')).toHaveLength(0);
    expect(useAuthStore.getState().isAuthenticated).toBe(true);
  });

  it('adds a named passkey, renames and removes one', async () => {
    const credential = { id: 'new', response: { attestationObject: 'a' } };
    browser.create.mockResolvedValue(browser.credential(credential));
    render(<AccountSettings onTokensRevoked={onTokensRevoked} />);
    const user = await open('mfa-add-passkey', 'right');
    await user.click(screen.getByTestId('account-confirm'));
    expect(await screen.findByTestId('account-success')).toHaveTextContent('Passkey added');
    expect(sent('POST auth/webauthn/register/begin')).toEqual([{ body: {}, stepUp: 'grant' }]);
    expect(sent('POST auth/webauthn/register/finish')).toEqual([
      { body: { name: 'My passkey', credential }, stepUp: null },
    ]);

    await user.click(screen.getByTestId('passkey-row-pk/1-rename'));
    await user.type(screen.getByTestId('passkey-name'), ' 2');
    await user.click(screen.getByTestId('account-confirm'));
    await waitFor(() => expect(screen.getByTestId('account-success')).toHaveTextContent('renamed'));
    expect(sent('POST auth/webauthn/credentials/pk%2F1/rename')).toEqual([
      { body: { name: 'Laptop 2' }, stepUp: null },
    ]);

    await user.click(screen.getByTestId('passkey-row-pk/1-remove'));
    await user.type(screen.getByTestId('account-current-password'), 'right');
    await user.click(screen.getByTestId('account-confirm'));
    await waitFor(() => expect(screen.getByTestId('account-success')).toHaveTextContent('removed'));
    expect(sent('DELETE auth/webauthn/credentials/pk%2F1')).toEqual([
      { body: undefined, stepUp: 'grant' },
    ]);
  });

  it('says a passkey needs a host name on an address that has none', async () => {
    browser.create.mockRejectedValue(
      new DOMException('This is an invalid domain.', 'SecurityError'),
    );
    render(<AccountSettings onTokensRevoked={onTokensRevoked} />);
    const user = await open('mfa-add-passkey', 'right');
    await user.click(screen.getByTestId('account-confirm'));
    expect(await screen.findByTestId('mfa-action-error')).toHaveTextContent(
      /server\.public_origin.*https:\/\/localhost/,
    );
  });

  it.each([
    [true, true, null],
    [false, false, 'Your password was changed. Sign in with the new password.'],
  ])(
    'changes the password; signedIn %s keeps this browser signed in: %s',
    async (signedIn, kept, notice) => {
      daemon['POST auth/password'] = () => json({ signedIn });
      render(<AccountSettings onTokensRevoked={onTokensRevoked} />);
      const user = await open('account-password-change', 'old');
      await user.type(screen.getByTestId('account-new-password'), 'a-long-passphrase');
      await user.click(screen.getByTestId('account-confirm'));
      await waitFor(() => expect(sent('POST auth/password')).toHaveLength(1));
      expect(sent('POST auth/password')[0]?.body).toEqual({
        currentPassword: 'old',
        newPassword: 'a-long-passphrase',
        revokeApiTokens: false,
      });
      expect(onTokensRevoked).not.toHaveBeenCalled();
      await waitFor(() =>
        expect(useAuthStore.getState()).toMatchObject({ isAuthenticated: kept, notice }),
      );
    },
  );

  it('keeps the API tokens unless asked to revoke them with the password', async () => {
    daemon['GET tokens'] = () =>
      json([{ id: 'a' }, { id: 'b' }, { id: 'c', revokedAt: '2026-01-01T00:00:00Z' }]);
    daemon['POST auth/password'] = () => json({ signedIn: true });
    render(<AccountSettings onTokensRevoked={onTokensRevoked} />);
    const user = await open('account-password-change', 'old');
    expect(await screen.findByText('2 API tokens stay active after the change.')).toBeVisible();
    await user.type(screen.getByTestId('account-new-password'), 'a-long-passphrase');
    await user.click(screen.getByRole('checkbox', { name: 'Also revoke all API tokens' }));
    await user.click(screen.getByTestId('account-confirm'));
    await waitFor(() => expect(onTokensRevoked).toHaveBeenCalledOnce());
    expect(sent('POST auth/password')[0]?.body).toMatchObject({ revokeApiTokens: true });
  });

  it('does not ask for the tokens of a viewer, who may not list them', async () => {
    role.canWrite = false;
    render(<AccountSettings onTokensRevoked={onTokensRevoked} />);
    await open('account-password-change');
    expect(sent('GET tokens')).toHaveLength(0);
    expect(screen.queryByTestId('mfa-action-error')).toBeNull();
  });

  it('signs out, or says it could not', async () => {
    daemon['POST auth/logout'] = () => json({ code: 'internal', message: 'x' }, 500);
    render(<AccountSettings onTokensRevoked={onTokensRevoked} />);
    const user = await open('account-sign-out');
    expect(await screen.findByTestId('mfa-action-error')).toHaveTextContent('could not confirm');
    expect(recheck).not.toHaveBeenCalled();
    daemon['POST auth/logout'] = () => json({});
    await user.click(screen.getByTestId('account-sign-out'));
    await waitFor(() => expect(recheck).toHaveBeenCalled());
  });
});

it.each([
  ['Corp SSO', 'You sign in through Corp SSO, which manages'],
  ['', 'You sign in through single sign-on, which manages'],
])('offers an account that %j manages nothing to change here', async (provider, text) => {
  daemon['GET auth/step-up/method'] = () => json({ method: 'sso', provider });
  render(<AccountSettings onTokensRevoked={onTokensRevoked} />);
  expect(await screen.findByTestId('account-managed')).toHaveTextContent(text);
  expect(screen.queryByTestId('account-security')).toBeNull();
  expect(sent('GET auth/webauthn/credentials')).toHaveLength(0);
});

it('says why the account could not be loaded', async () => {
  daemon['GET auth/step-up/method'] = () =>
    json({ code: 'unavailable', message: 'The user store is unavailable.' }, 503);
  render(<AccountSettings onTokensRevoked={onTokensRevoked} />);
  expect(await screen.findByTestId('account-unavailable')).toHaveTextContent('unavailable');
});
