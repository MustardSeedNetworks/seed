import { skipSetupWizard } from '@mustardseednetworks/ui-shared/e2e/auth';
import { expect, type Page, type Route } from '@playwright/test';
import { test } from './fixtures';
import { sidebarSettingsButton } from './helpers/auth';

/**
 * An admin reactivates a deactivated account from Settings → Account → Users.
 *
 * The suite's daemon is unlicensed, and creating a second user needs the Pro
 * multi_user feature, so the daemon only ever has its own admin. The other
 * account and its update are served here; the request the page sends is the
 * one asserted. internal/api's TestUserReactivation pins what the daemon does
 * with that request.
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
    if (route.request().method() !== 'PATCH') {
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

  await expect(page.getByTestId('deactivate-user-carol')).toBeVisible();
  expect(sent).toEqual([{ isActive: true }]);
});
