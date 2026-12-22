import { AUTH_STORAGE_STATE } from '@mustardseednetworks/ui-shared/e2e/auth';
import { expect } from '@playwright/test';
import { test } from './fixtures';
import { sidebarSettingsButton } from './helpers/auth';

/**
 * API tokens are found by searching for them (seed#4150). They sit in Settings,
 * under Account, which nothing in the name points to.
 */

test.use({ storageState: AUTH_STORAGE_STATE });

for (const query of ['token', 'API', 'PAT']) {
  test(`searching for "${query}" opens API Tokens`, async ({ page }) => {
    await page.goto('/');
    await expect(page.getByTestId('page-header-title')).toBeVisible();
    await page.keyboard.press('ControlOrMeta+k');
    await page.getByPlaceholder('Search pages and actions…').fill(query);
    await page.getByRole('option', { name: /^API tokens/ }).click();

    const drawer = page.getByTestId('settings-drawer');
    await expect(drawer.getByRole('tab', { name: 'Account' })).toHaveAttribute(
      'aria-selected',
      'true',
    );
    await expect(drawer.getByLabel('Token name')).toBeVisible();
  });
}

test('the search opens API Tokens again after another tab was used', async ({ page }) => {
  await page.goto('/');
  await sidebarSettingsButton(page).click();
  const drawer = page.getByTestId('settings-drawer');
  await drawer.getByRole('tab', { name: 'About' }).click();
  await drawer.getByRole('button', { name: 'Close' }).first().click();
  await expect(drawer).toBeHidden();

  await page.keyboard.press('ControlOrMeta+k');
  await page.getByPlaceholder('Search pages and actions…').fill('token');
  await page.getByRole('option', { name: /^API tokens/ }).click();
  await expect(drawer.getByLabel('Token name')).toBeVisible();
});
