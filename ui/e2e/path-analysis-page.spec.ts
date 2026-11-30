import { expect, test } from '@playwright/test';
import { skipSetupWizard } from './helpers/auth';

/**
 * Discover & Trace (/path) E2E
 *
 * - Page renders with the proper heading
 * - Discovery and packet capture render on every tier, outside the
 *   path-analysis gate
 */

test.describe('Discover & Trace page', () => {
  test.beforeEach(async ({ page }) => {
    await skipSetupWizard(page);
    await page.goto('/path');
    await expect(page.getByTestId('page-header-title')).toBeVisible({
      timeout: 10000,
    });
  });

  test('should render the page header with the Discover & Trace title', async ({ page }) => {
    await expect(page.getByTestId('page-header-title')).toBeVisible();
    await expect(page.getByTestId('page-header-description')).toBeVisible();
  });

  test('carries discovery and packet capture', async ({ page }) => {
    await expect(page.getByTestId('page-header-title')).toHaveText('Discover & Trace');
    await expect(page.getByTestId('discovery-scan-button').first()).toBeVisible();
    await expect(page.getByTestId('packet-capture')).toBeVisible();
  });

  test('should land on the /path route', async ({ page }) => {
    await expect(page).toHaveURL(/\/path$/);
  });
});
