import type { APIRequestContext, Page } from '@playwright/test';
import { expect } from '@playwright/test';
import { loginAndAwaitDashboard, openAccountSettings } from './helpers/auth';
import { confirmedHeaders, test as ownDaemonTest } from './helpers/own-daemon';
import { totpCode, wrongTotpCode } from './helpers/totp';

/**
 * A user changes the password and adds an authenticator app in Settings >
 * Account, then signs in with them. Each test makes an account of its own on
 * the trial daemon, so nothing here touches the shared administrator.
 * mfa-totp.serial covers enrolment and removal on an unlicensed daemon.
 */

const PASSWORD = 'Seed-E2E-Account-Passphrase-2026!'; // gitleaks:allow — test fixture, for the accounts this spec creates
const NEXT_PASSWORD = 'Seed-E2E-Changed-Passphrase-2026!'; // gitleaks:allow — test fixture, what the spec changes it to

interface Account {
  username: string;
  password: string;
}

async function createAccount(admin: APIRequestContext, purpose: string): Promise<Account> {
  const account = { username: `e2e-${purpose}-${Date.now()}`, password: PASSWORD };
  const created = await admin.post('/api/v1/users', {
    headers: await confirmedHeaders(admin),
    data: { ...account, role: 'viewer' },
  });
  expect(created.ok(), await created.text()).toBe(true);
  return account;
}

/**
 * `visitor` is another browser, signed out. It is closed after the test: the
 * worker's browser outlives it, and a dashboard left open keeps polling and
 * slows every later test in that worker (#4517).
 */
const test = ownDaemonTest.extend<{ visitor: Page }>({
  visitor: async ({ browser }, use) => {
    const context = await browser.newContext({ storageState: { cookies: [], origins: [] } });
    const page = await context.newPage();
    await page.goto('/');
    await expect(page.getByTestId('login-title')).toBeVisible();
    await use(page);
    await context.close();
  },
});

async function submitPassword(page: Page, { username, password }: Account): Promise<void> {
  await page.getByTestId('login-username').fill(username);
  await page.getByTestId('login-password').fill(password);
  await page.getByTestId('login-submit').click();
}

test('a changed password keeps this browser signed in, ends the others and replaces the old one', async ({
  context,
  visitor: here,
  playwright,
  trial,
}) => {
  const account = await createAccount(context.request, 'password');
  await loginAndAwaitDashboard(here, account);
  const elsewhere = await playwright.request.newContext({
    baseURL: trial.daemon.url,
    ignoreHTTPSErrors: true,
    storageState: { cookies: [], origins: [] },
    extraHTTPHeaders: { 'X-Forwarded-For': trial.daemon.nextClientAddress() },
  });
  expect((await elsewhere.post('/api/v1/auth/login', { data: account })).status()).toBe(200);
  expect((await elsewhere.get('/api/v1/users/me')).status()).toBe(200);

  await openAccountSettings(here);
  await here.getByTestId('account-password-change').click();
  await here.getByTestId('account-current-password').fill('not-the-password');
  await here.getByTestId('account-new-password').fill(NEXT_PASSWORD);
  await here.getByTestId('account-confirm').click();
  await expect(here.getByText('The current password is wrong.')).toBeVisible();

  await here.getByTestId('account-current-password').fill(PASSWORD);
  await here.getByTestId('account-new-password').fill(NEXT_PASSWORD);
  await here.getByTestId('account-confirm').click();
  await expect(here.getByTestId('account-success')).toBeVisible();

  await here.reload();
  await expect(here.getByTestId('page-header-title')).toBeVisible();
  expect((await elsewhere.get('/api/v1/users/me')).status()).toBe(401);

  expect((await elsewhere.post('/api/v1/auth/login', { data: account })).status()).toBe(401);
  const changed = { ...account, password: NEXT_PASSWORD };
  expect((await elsewhere.post('/api/v1/auth/login', { data: changed })).status()).toBe(200);
  await elsewhere.dispose();
});

test('a tab goes on after another tab renewed the session', async ({ context, visitor: page }) => {
  const account = await createAccount(context.request, 'tabs');
  await loginAndAwaitDashboard(page, account);
  await openAccountSettings(page);
  await page.getByTestId('account-password-change').click();
  await page.getByTestId('account-current-password').fill(PASSWORD);
  await page.getByTestId('account-new-password').fill('too-short');
  /** Sends the form and resolves once the daemon has answered about the password itself. */
  const passwordRefused = async () => {
    const answered = page.waitForResponse(
      (r) => r.url().endsWith('/api/v1/auth/password') && r.status() === 400,
    );
    await page.getByTestId('account-confirm').click();
    await answered;
  };
  await passwordRefused();

  // The other tab renews the session for both while this one is quiet, so this
  // one still holds the CSRF token of the session that was replaced.
  await page.route('**/api/**', (route) => route.abort());
  await page.context().clearCookies({ name: /_access$/ });
  const other = await page.context().newPage();
  await other.goto('/');
  await expect(other.getByTestId('page-header-title')).toBeVisible();
  await page.unroute('**/api/**');

  await passwordRefused();
  await expect(page.getByTestId('login-title')).toHaveCount(0);
});

test('an authenticator app turned on in Settings is asked for at the next sign-in', async ({
  context,
  visitor: page,
}) => {
  const account = await createAccount(context.request, 'totp');
  await loginAndAwaitDashboard(page, account);

  await openAccountSettings(page);
  await page.getByTestId('mfa-setup-totp').click();
  await page.getByTestId('account-current-password').fill(PASSWORD);
  await page.getByTestId('account-confirm').click();
  const shown = page.getByTestId('mfa-totp-secret');
  await expect(shown).toHaveText(/^[A-Z2-7]{16,}$/);
  const secret = (await shown.textContent()) ?? '';
  await page.getByTestId('mfa-totp-code').fill(totpCode(secret));
  await page.getByTestId('account-confirm').click();
  await expect(page.getByTestId('mfa-disable-totp')).toBeVisible();
  await page.getByTestId('account-sign-out').click();

  // A wrong code spends the challenge: back to the password.
  await submitPassword(page, account);
  await page.getByTestId('mfa-code-input').fill(wrongTotpCode(secret));
  await page.getByTestId('mfa-submit').click();
  await expect(page.getByTestId('login-password')).toBeVisible();
  await expect(page.getByTestId('login-action-error')).toBeVisible();
  expect((await page.request.get('/api/v1/users/me')).status()).toBe(401);

  // Enrolment used this period's code, so sign in with the next one.
  await submitPassword(page, account);
  await page.getByTestId('mfa-code-input').fill(totpCode(secret, 1));
  await page.getByTestId('mfa-submit').click();
  await expect(page.getByTestId('page-header-title')).toBeVisible();
});
