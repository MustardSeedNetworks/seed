import { skipSetupWizard } from '@mustardseednetworks/ui-shared/e2e/auth';
import { expect } from '@playwright/test';
import { test } from './fixtures';
import { sidebarSettingsButton } from './helpers/auth';

/**
 * A button that is disabled while it works loses the focus, and the browser
 * gives it to the page. Settings must take it back, or Escape and Tab stop
 * reaching the drawer (roots#792). jsdom keeps the focus on a disabled button,
 * so only a browser can show this.
 */
test('Escape and Tab still work in Settings after Check now', async ({ page }) => {
  const state = {
    settings: { mode: 'check', source: '' },
    availability: null,
    lastAttempt: null,
    requestPending: false,
    runActive: false,
    rollback: null,
    updater: null,
  };
  let checks = 0;
  await skipSetupWizard(page);
  await page.route('**/api/v1/update', (route) => route.fulfill({ json: state }));
  const checkNow = page.getByTestId('update-check-now');
  await page.route('**/api/v1/update/check', async (route) => {
    // The focus is lost once the disabled button is drawn, so answer after that.
    await expect(checkNow).toBeDisabled();
    await page.evaluate(() => new Promise((done) => requestAnimationFrame(() => setTimeout(done))));
    await route.fulfill({ json: state });
    checks++;
  });

  await page.goto('/');
  const drawer = page.getByTestId('settings-drawer');
  const check = async (count: number) => {
    await sidebarSettingsButton(page).click();
    await drawer.getByRole('tab', { name: 'About' }).click();
    await checkNow.focus();
    await page.keyboard.press('Enter');
    await expect.poll(() => checks).toBe(count);
    await expect(checkNow).toBeEnabled();
  };

  await check(1);
  await page.keyboard.press('Escape');
  await expect(drawer).toBeHidden();

  await check(2);
  await page.keyboard.press('Tab');
  await expect(drawer.locator(':focus')).toHaveCount(1);
});
