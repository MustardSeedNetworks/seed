import { expect } from '@playwright/test';
import { sidebarSettingsButton } from './helpers/auth';
import { confirmedHeaders, confirmInDialog, test } from './helpers/own-daemon';

/**
 * An administrator gets a colleague back into their account: one dialog, one
 * password confirmation. internal/api pins which factors, tokens and sessions
 * go; here a real daemon answers the page.
 */

const FIRST = 'Seed-E2E-First-Passphrase-2026!'; // gitleaks:allow — test fixture, for the account this spec creates
const SECOND = 'Seed-E2E-Second-Passphrase-2026!'; // gitleaks:allow — as above

test("an administrator resets another user's sign-in with one confirmation", async ({
  page,
  playwright,
  trial,
}) => {
  const username = `e2e-reset-${Date.now()}`;
  await page.goto('/');
  await expect(page.getByTestId('page-header-title')).toBeVisible();
  const created = await page.request.post('/api/v1/users', {
    headers: await confirmedHeaders(page.request),
    data: { username, password: FIRST, role: 'operator' },
  });
  expect(created.ok(), await created.text()).toBe(true);
  const colleague = await playwright.request.newContext({
    baseURL: trial.daemon.url,
    ignoreHTTPSErrors: true,
    storageState: { cookies: [], origins: [] },
    extraHTTPHeaders: { 'X-Forwarded-For': trial.daemon.nextClientAddress() },
  });
  const signIn = (password: string) =>
    colleague.post('/api/v1/auth/login', { data: { username, password } });
  expect((await signIn(FIRST)).status()).toBe(200);

  await sidebarSettingsButton(page).click();
  await page.getByRole('tab', { name: 'Account' }).click();
  await page.getByRole('button', { name: 'Users' }).click();
  await page.getByTestId(`reset-sign-in-${username}`).click();
  const dialog = page.getByTestId('reset-sign-in-dialog');
  await expect(dialog).toContainText("revokes this person's API tokens and signs them out");
  await dialog.getByTestId('reset-sign-in-password').check();
  await dialog.getByTestId('reset-sign-in-new-password').fill(SECOND);
  await dialog.getByTestId('reset-sign-in-factors').check();
  await dialog.getByTestId('reset-sign-in-confirm').click();
  await confirmInDialog(page);
  await expect(page.getByTestId('users-sign-in-reset')).toContainText(username);

  expect((await colleague.get('/api/v1/users/me')).status()).toBe(401);
  expect((await signIn(FIRST)).status()).toBe(401);
  expect((await signIn(SECOND)).status()).toBe(200);
  await colleague.dispose();
});
