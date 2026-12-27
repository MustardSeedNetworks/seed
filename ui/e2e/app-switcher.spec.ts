import { skipSetupWizard } from '@mustardseednetworks/ui-shared/e2e/auth';
import { expect } from '@playwright/test';
import { test } from './fixtures';

const SIBLINGS = '**/api/v1/fleet/siblings';

test.describe('Rail app switcher', () => {
  test.beforeEach(async ({ page }) => {
    await skipSetupWizard(page);
  });

  // The browser has heard of no sibling yet, and the pointer rests on a page link of
  // the open rail when the answer comes. Only a collapsed rail waits for it to leave.
  test('lists a sibling on the first load and links to it on this host', async ({ page }) => {
    let answer = () => {};
    const pointed = new Promise<void>((resolve) => {
      answer = resolve;
    });
    await page.route(SIBLINGS, async (route) => {
      await pointed;
      await route.fulfill({
        json: {
          siblings: [{ product: 'stem', displayName: 'Stem', port: 8444, version: 'v1.0.0' }],
        },
      });
    });
    await page.goto('/');
    await page.getByTestId('sidebar-desktop').getByRole('link').nth(1).hover();
    answer();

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
