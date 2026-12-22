import { expect, test } from '@playwright/test';

import { addPasskey, loginAndAwaitDashboard, TEST_CREDENTIALS } from './helpers/auth';

/**
 * Passkey enrolment and username-free sign-in against the real daemon
 * (D-SEED-114, #3644), with Chromium's virtual authenticator standing in for a
 * platform authenticator.
 *
 * WebAuthn refuses an IP address as a relying party, and the harness serves
 * 127.0.0.1, so this spec signs in at https://localhost:<port>: the daemon's
 * relying party when no public origin is configured. It enrols a passkey on the
 * shared `admin` account, which a password sign-in ignores, so it runs in the
 * `serial-admin` project with the other account-changing specs. WebKit has no
 * virtual authenticator; this flow runs on Chromium only.
 */
test.use({ storageState: { cookies: [], origins: [] } });

test('enrols a passkey on the security page and signs in with it, naming no account', async ({
  page,
  baseURL,
}) => {
  const origin = new URL(baseURL ?? '');
  origin.hostname = 'localhost';

  const cdp = await page.context().newCDPSession(page);
  await cdp.send('WebAuthn.enable');
  await cdp.send('WebAuthn.addVirtualAuthenticator', {
    options: {
      protocol: 'ctap2',
      transport: 'internal',
      hasResidentKey: true,
      hasUserVerification: true,
      isUserVerified: true,
      automaticPresenceSimulation: true,
    },
  });

  await page.goto(`${origin.origin}/`);
  await loginAndAwaitDashboard(page);

  const finish = page.waitForResponse(
    (candidate) =>
      candidate.url().includes('/api/v1/auth/webauthn/register/finish') &&
      candidate.request().method() === 'POST',
  );
  await page.goto(`${origin.origin}/security`);
  await addPasskey(page);
  expect((await finish).status(), 'register/finish refused the new passkey').toBe(200);

  // Sign out by dropping the session, then sign in with the passkey alone.
  await page.context().clearCookies();
  await page.goto(`${origin.origin}/`);
  const signedIn = page.waitForRequest('**/api/v1/auth/webauthn/login/finish');
  await page.getByTestId('login-passkey').click();
  await expect(page.getByTestId('page-header-title')).toBeVisible();

  // The ceremony cookie was spent: the same assertion cannot sign in twice.
  const assertion: unknown = (await signedIn).postDataJSON();
  const replay = await page.request.post(`${origin.origin}/api/v1/auth/webauthn/login/finish`, {
    data: assertion,
  });
  expect(replay.status()).toBe(400);
});

test('says a passkey needs a host name when Seed is opened by IP address', async ({ page }) => {
  await page.goto('/');
  await page.getByTestId('login-passkey').click();
  await expect(page.getByTestId('login-action-error')).toContainText('Passkeys need a host name');

  await loginAndAwaitDashboard(page);
  await page.goto('/security');
  await page.getByTestId('mfa-add-passkey').click();
  await page.getByTestId('account-current-password').fill(TEST_CREDENTIALS.password);
  await page.getByTestId('account-confirm').click();
  await expect(page.getByTestId('mfa-action-error')).toContainText('server.public_origin');
});
