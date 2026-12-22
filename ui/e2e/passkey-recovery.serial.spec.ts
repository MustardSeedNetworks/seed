import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { AUTH_STORAGE_STATE } from '@mustardseednetworks/ui-shared/e2e/auth';
import { expect, type Page, test } from '@playwright/test';

import { addPasskey, loginAndAwaitDashboard, TEST_CREDENTIALS } from './helpers/auth';
import { signIn } from './helpers/sign-in';

const __dirname = dirname(fileURLToPath(import.meta.url));

/**
 * "Forgot password?" with a passkey against the real daemon (SEED-RECOVERY),
 * with Chromium's virtual authenticator standing in for a platform
 * authenticator. WebKit has none, so this runs on Chromium only.
 *
 * A throwaway account is not available (POST /api/v1/users answers 402 on the
 * Free daemon the harness runs), so this resets the shared `admin` account:
 * once through the page to a temporary password, then back through the API.
 * Each reset ends every admin session, the suite's saved one included, so the
 * spec signs in again and rewrites that saved state, as global-setup wrote it.
 * It runs in the `serial-admin` project, which finishes before the parallel
 * suite starts. WebAuthn refuses an IP address as a relying party, so the page
 * runs at https://localhost:<port>.
 */
test.use({ storageState: { cookies: [], origins: [] } });

const TEMPORARY_PASSWORD = 'Seed-E2E-Recovered-Lantern-Harbor-41!'; // gitleaks:allow — test fixture

/** Resets the admin password with the enrolled passkey, through the API. */
async function recoverThroughApi(page: Page, password: string): Promise<number> {
  return page.evaluate(async (newPassword) => {
    const post = (path: string, body: unknown): Promise<Response> =>
      fetch(`/api/v1/recovery/passkey/${path}`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(body),
      });
    const begin = await post('begin', {});
    const { publicKey } = (await begin.json()) as {
      publicKey: PublicKeyCredentialRequestOptionsJSON;
    };
    const credential = (await navigator.credentials.get({
      publicKey: PublicKeyCredential.parseRequestOptionsFromJSON(publicKey),
    })) as PublicKeyCredential;
    const finish = await post('finish', credential.toJSON());
    const { grant } = (await finish.json()) as { grant: string };
    const complete = await post('complete', { grant, password: newPassword });
    return complete.status;
  }, password);
}

async function passwordSignInStatus(page: Page, password: string): Promise<number> {
  return page.evaluate(
    async ({ username, password: candidate }) =>
      (
        await fetch('/api/v1/auth/login', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ username, password: candidate }),
        })
      ).status,
    { username: TEST_CREDENTIALS.username, password },
  );
}

test('resets a forgotten password with a passkey from the sign-in page', async ({
  page,
  browser,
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
  const enrolled = page.waitForResponse(
    (candidate) =>
      candidate.url().includes('/api/v1/auth/webauthn/register/finish') &&
      candidate.request().method() === 'POST',
  );
  await page.goto(`${origin.origin}/security`);
  await addPasskey(page);
  expect((await enrolled).status(), 'register/finish refused the new passkey').toBe(200);

  await page.context().clearCookies();
  await page.goto(`${origin.origin}/`);
  let changed = false;
  try {
    await page.getByTestId('forgot-password').click();
    await page.getByTestId('recovery-use-passkey').click();
    await expect(page.getByTestId('passkey-recovery')).toBeVisible();
    await page.getByTestId('passkey-recovery-start').click();
    await page.getByTestId('passkey-recovery-password').fill(TEMPORARY_PASSWORD);
    const completed = page.waitForResponse((candidate) =>
      candidate.url().includes('/api/v1/recovery/passkey/complete'),
    );
    await page.getByTestId('passkey-recovery-submit').click();
    expect((await completed).status(), 'recovery/passkey/complete refused the reset').toBe(204);
    changed = true;
    await expect(page.getByTestId('passkey-recovery-done')).toBeVisible();

    expect(await passwordSignInStatus(page, TEST_CREDENTIALS.password)).toBe(401);
    expect(await passwordSignInStatus(page, TEMPORARY_PASSWORD)).toBe(200);

    await page.getByTestId('passkey-recovery-sign-in').click();
    await expect(page.getByTestId('forgot-password')).toBeVisible();
  } finally {
    if (changed) {
      expect(await recoverThroughApi(page, TEST_CREDENTIALS.password), 'restoring admin').toBe(204);
      const context = await browser.newContext({ baseURL, ignoreHTTPSErrors: true });
      try {
        await signIn(context);
        await context.storageState({ path: resolve(__dirname, '..', AUTH_STORAGE_STATE) });
      } finally {
        await context.close();
      }
    }
  }
});
