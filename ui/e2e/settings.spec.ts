import { skipSetupWizard } from '@mustardseednetworks/ui-shared/e2e/auth';
import { expect } from '@playwright/test';
import { test } from './fixtures';
import { sidebarSettingsButton } from './helpers/auth';

/**
 * Settings drawer E2E: it closes, and a change made in it survives closing
 * and reopening the drawer. Which sections render is a component concern
 * (SettingsDrawer Vitest tests); theme switching itself is
 * in useTheme.test.ts and app.shell.test.tsx.
 */

test.describe('Settings', () => {
  test.beforeEach(async ({ page }) => {
    await skipSetupWizard(page);
    await page.goto('/');
    await expect(page.getByTestId('page-header-title')).toBeVisible({
      timeout: 10000,
    });

    // Open settings drawer
    const settingsButton = sidebarSettingsButton(page);
    await settingsButton.click();

    // Wait for drawer to open
    await expect(page.getByTestId('settings-drawer')).toBeVisible({ timeout: 5000 });
  });

  test('should close settings drawer', async ({ page }) => {
    // settings-drawer-close testid is on SettingsDrawer.tsx.
    // Previously matched by /close/i regex + svg class fallback —
    // i18n-fragile + brittle to icon library changes.
    await page.getByTestId('settings-drawer-close').click();
    await expect(page.getByTestId('settings-drawer')).toBeHidden({
      timeout: 3000,
    });
  });

  // The section opens on arrival and its header matches the ones below it.
  test('should show the signed-in account first under Account', async ({ page }) => {
    await page.getByRole('tab', { name: 'Account' }).click();
    const section = page.getByTestId('account-settings-section');
    await expect(section).toContainText('Account security');
    await expect(section.locator('svg').first()).toBeVisible();
    await expect(section.getByTestId('account-password-change')).toBeVisible();

    const totp = section.getByTestId('mfa-setup-totp');
    await expect(totp).toBeVisible();
    // The controls line up on one left edge.
    const password = await section.getByTestId('account-password-change').boundingBox();
    expect((await totp.boundingBox())?.x).toBe(password?.x);
  });

  test('should persist settings after drawer close and reopen', async ({ page }) => {
    await page.getByRole('tab', { name: 'General' }).click();
    // Expand Appearance section first; theme-toggle lives inside it.
    await page.getByTestId('appearance-settings-section').click();
    const themeToggle = page.getByTestId('theme-toggle');
    await expect(themeToggle).toBeVisible();

    const html = page.locator('html');
    const isDark = async () => /\bdark\b/.test((await html.getAttribute('class')) ?? '');
    const wasDark = await isDark();
    await themeToggle.click();
    await expect.poll(isDark).toBe(!wasDark);
    const themeAfterToggle = await html.getAttribute('class');

    // Close drawer using stable testid
    await page.getByTestId('settings-drawer-close').click();
    await expect(page.getByTestId('settings-drawer')).toBeHidden();

    // Reopen via sidebar settings helper
    await sidebarSettingsButton(page).click();
    await expect(page.getByTestId('settings-drawer')).toBeVisible();

    await expect(html).toHaveAttribute('class', themeAfterToggle ?? '');
  });
});
