import { skipSetupWizard } from '@mustardseednetworks/ui-shared/e2e/auth';
import { expect, type Page, type Route } from '@playwright/test';
import { test } from './fixtures';
import { sidebarSettingsButton, TEST_CREDENTIALS } from './helpers/auth';

/**
 * An admin reactivates a deactivated account from Settings → Account → Users.
 *
 * The suite's daemon is unlicensed, and creating a second user needs the Pro
 * multi_user feature, so the daemon only ever has its own admin. The other
 * account and its update are served here; the request the page sends is the
 * one asserted. The first attempt goes to the real daemon, which refuses it for
 * want of a step-up (D-SEED-167); only the retry carrying the token is answered
 * here. internal/api's TestUserReactivation pins what the daemon does with it.
 */

interface StubUser {
  id: number;
  username: string;
  role: string;
  isActive: boolean;
  authProvider: string;
}

async function serveCarol(page: Page, carol: StubUser, sent: unknown[]): Promise<void> {
  await page.route('**/api/v1/users', async (route: Route) => {
    if (route.request().method() !== 'GET') {
      await route.fallback();
      return;
    }
    const me = await (
      await route.fetch({
        url: route
          .request()
          .url()
          .replace(/\/users$/, '/users/me'),
      })
    ).json();
    await route.fulfill({ json: [me, carol] });
  });
  await page.route('**/api/v1/users/carol', async (route: Route) => {
    const confirmed = route.request().headers()['x-seed-step-up'] !== undefined;
    if (route.request().method() !== 'PATCH' || !confirmed) {
      await route.fallback();
      return;
    }
    const body = route.request().postDataJSON() as { isActive?: boolean };
    sent.push(body);
    carol.isActive = body.isActive ?? carol.isActive;
    await route.fulfill({ json: carol });
  });
}

async function openUsers(page: Page): Promise<void> {
  await page.goto('/');
  await expect(page.getByTestId('page-header-title')).toBeVisible({
    timeout: 10000,
  });
  await sidebarSettingsButton(page).click();
  await expect(page.getByTestId('settings-drawer')).toBeVisible({
    timeout: 5000,
  });
  await page.getByRole('tab', { name: 'Account' }).click();
  await page
    .getByTestId('settings-drawer')
    .getByRole('button', { name: 'Users', exact: true })
    .click();
  await expect(page.getByTestId('users-settings-section')).toBeVisible();
}

test('an admin reactivates a deactivated user from the users panel', async ({ page }) => {
  const carol: StubUser = {
    id: 99,
    username: 'carol',
    role: 'operator',
    isActive: false,
    authProvider: 'local',
  };
  const sent: unknown[] = [];
  await skipSetupWizard(page);
  await serveCarol(page, carol, sent);
  await openUsers(page);

  const reactivate = page.getByTestId('reactivate-user-carol');
  await expect(reactivate).toBeVisible();
  await reactivate.click();
  const dialog = page.getByTestId('step-up-dialog');
  await expect(dialog).toBeVisible();
  expect(sent).toEqual([]);
  await dialog.getByTestId('step-up-password').fill(TEST_CREDENTIALS.password);
  await dialog.getByTestId('step-up-confirm').click();
  await expect(dialog).toBeHidden();

  await expect(page.getByTestId('deactivate-user-carol')).toBeVisible();
  expect(sent).toEqual([{ isActive: true }]);
});

test('cancelling the password prompt leaves the user deactivated', async ({ page }) => {
  const carol: StubUser = {
    id: 99,
    username: 'carol',
    role: 'operator',
    isActive: false,
    authProvider: 'local',
  };
  const sent: unknown[] = [];
  await skipSetupWizard(page);
  await serveCarol(page, carol, sent);
  await openUsers(page);

  await page.getByTestId('reactivate-user-carol').click();
  const dialog = page.getByTestId('step-up-dialog');
  await dialog.getByTestId('step-up-cancel').click();

  await expect(dialog).toBeHidden();
  await expect(page.getByTestId('users-settings-error')).toBeVisible();
  await expect(page.getByTestId('reactivate-user-carol')).toBeVisible();
  expect(sent).toEqual([]);
});

/** TestAdminResetsAUsersFactors (internal/api) pins what the daemon does. */
test("an admin resets another user's sign-in factors after confirming", async ({ page }) => {
  const carol: StubUser = {
    id: 99,
    username: 'carol',
    role: 'operator',
    isActive: true,
    authProvider: 'local',
  };
  let resets = 0;
  await skipSetupWizard(page);
  await serveCarol(page, carol, []);
  await page.route('**/api/v1/users/carol/factors', async (route: Route) => {
    // Unconfirmed, it reaches the daemon, which asks for the password.
    if (route.request().headers()['x-seed-step-up'] === undefined) {
      await route.fallback();
      return;
    }
    expect(route.request().method()).toBe('DELETE');
    resets += 1;
    await route.fulfill({ status: 204 });
  });
  await openUsers(page);

  await page.getByTestId('reset-factors-carol').click();
  expect(resets).toBe(0);
  await page
    .getByTestId('confirm-dialog')
    .getByRole('button', { name: 'Reset sign-in factors' })
    .click();
  const dialog = page.getByTestId('step-up-dialog');
  await dialog.getByTestId('step-up-password').fill(TEST_CREDENTIALS.password);
  await dialog.getByTestId('step-up-confirm').click();
  await expect(dialog).toBeHidden();

  await expect(page.getByTestId('users-factors-reset')).toContainText('carol');
  expect(resets).toBe(1);
});
