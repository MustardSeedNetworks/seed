import type { APIRequestContext, Browser, Page } from '@playwright/test';
import { expect } from '@playwright/test';
import { loginAndAwaitDashboard, openAccountSettings } from './helpers/auth';
import { confirmedHeaders, test } from './helpers/own-daemon';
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

/** Another browser, signed out; the test closes it with the browser. */
async function openSignIn(browser: Browser): Promise<Page> {
  const context = await browser.newContext({ storageState: { cookies: [], origins: [] } });
  const page = await context.newPage();
  await page.goto('/');
  await expect(page.getByTestId('login-title')).toBeVisible();
  return page;
}

async function submitPassword(page: Page, { username, password }: Account): Promise<void> {
  await page.getByTestId('login-username').fill(username);
  await page.getByTestId('login-password').fill(password);
  await page.getByTestId('login-submit').click();
}

test('a changed password keeps this browser signed in, ends the others and replaces the old one', async ({
  context,
  browser,
  playwright,
  trial,
}) => {
  const account = await createAccount(context.request, 'password');
  const here = await openSignIn(browser);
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

test('an authenticator app turned on in Settings is asked for at the next sign-in', async ({
  context,
  browser,
}) => {
  const account = await createAccount(context.request, 'totp');
  const page = await openSignIn(browser);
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
