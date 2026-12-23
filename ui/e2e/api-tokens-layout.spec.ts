import { AUTH_STORAGE_STATE } from '@mustardseednetworks/ui-shared/e2e/auth';
import { expect } from '@playwright/test';
import { test } from './fixtures';
import { sidebarSettingsButton } from './helpers/auth';

/**
 * Every token can be revoked without scrolling its list sideways. The list is
 * stubbed: creating tokens needs a Pro licence, and the layout needs a long name.
 */

test.use({ storageState: AUTH_STORAGE_STATE });

for (const width of [1440, 390]) {
  test(`every token can be revoked at ${width} px`, async ({ page }) => {
    await page.route('**/api/v1/tokens', (route) =>
      route.fulfill({
        json: Array.from({ length: 8 }, (_, i) => ({
          id: `${i}`,
          name: i === 0 ? 'm'.repeat(64) : `script-${i}`,
          prefix: `sd_pat_ab12${i}`,
          createdAt: `2026-12-0${8 - i}T10:00:00Z`,
          ...(i % 2 ? { scope: 'viewer' } : {}),
        })),
      }),
    );
    await page.goto('/');
    await sidebarSettingsButton(page).click();
    await page.setViewportSize({ width, height: 844 });
    const drawer = page.getByTestId('settings-drawer');
    await drawer.getByRole('tab', { name: 'Account' }).click();
    await drawer.getByRole('button', { name: /^API Tokens/ }).click();

    const revoke = drawer.getByRole('button', { name: 'Revoke' });
    await expect(revoke).toHaveCount(8);
    const table = drawer.getByRole('table', { name: 'API Tokens' });
    expect(
      await table.evaluate((el) => {
        const frame = el.parentElement as HTMLElement;
        return frame.scrollWidth - frame.clientWidth;
      }),
      'the list scrolls sideways',
    ).toBeLessThanOrEqual(0);
  });
}
