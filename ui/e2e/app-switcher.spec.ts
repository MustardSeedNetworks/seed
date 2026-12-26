import { skipSetupWizard } from '@mustardseednetworks/ui-shared/e2e/auth';
import { expect } from '@playwright/test';
import { test } from './fixtures';

const SIBLINGS = '**/api/v1/fleet/siblings';

test.describe('Rail app switcher', () => {
  test.beforeEach(async ({ page }) => {
    await skipSetupWizard(page);
  });

  test('lists a running sibling and links to it on this host', async ({ page }) => {
    await page.route(SIBLINGS, (route) =>
      route.fulfill({
        json: {
          siblings: [{ product: 'stem', displayName: 'Stem', port: 8444, version: 'v1.0.0' }],
        },
      }),
    );
    await page.goto('/');
    // The rail draws what an earlier page load heard, so that no button moves.
    await expect
      .poll(() => page.evaluate(() => localStorage.getItem('msn-fleet-siblings')))
      .toContain('stem');
    await page.reload();

    await page.getByTestId('rail-apps').click();

    const link = page.getByTestId('rail-apps-stem');
    const { hostname } = new URL(page.url());
    await expect(link).toHaveAttribute('href', `https://${hostname}:8444/`);
    await expect(link).toHaveAttribute('target', '_blank');
  });

  test('draws nothing when no sibling runs', async ({ page }) => {
    await page.route(SIBLINGS, (route) => route.fulfill({ json: { siblings: [] } }));
    await page.goto('/');

    await expect(page.getByTestId('rail-footer')).toBeVisible();
    await expect(page.getByTestId('rail-apps')).toHaveCount(0);
  });
});
