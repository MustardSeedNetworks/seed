import { skipSetupWizard } from '@mustardseednetworks/ui-shared/e2e/auth';
import { expect, type Page } from '@playwright/test';
import { test } from './fixtures';

/**
 * Scheduled reports card on /reports (#3209), against the E2E daemon.
 *
 * Schedules are Pro (`scheduled_reports`). The suite's daemon is unlicensed
 * (seed#2688), so these tests show the page by intercepting GET
 * /api/v1/license, and the daemon answers for itself: a save reaches POST
 * /report-schedules and is refused, and the editor stays open with the reason —
 * the gate is not only the page's. report-schedules-licensed.spec.ts creates
 * schedules on a daemon of its own.
 */

const PRO_LICENCE = {
  tier: 'Pro',
  tierValue: 2,
  isTrialMode: false,
  canMintTokens: true,
  activated: true,
  features: ['export_csv_json', 'scheduled_reports'],
};

async function openReports(page: Page): Promise<void> {
  await page.route('**/api/v1/license', (route) => route.fulfill({ json: PRO_LICENCE }));
  await page.goto('/reports');
  await expect(page.getByTestId('page-header-title')).toBeVisible({ timeout: 10000 });
}

async function save(page: Page): Promise<void> {
  const write = page.waitForResponse(
    (r) =>
      ['POST', 'PUT'].includes(r.request().method()) &&
      r.url().includes('/api/v1/report-schedules'),
  );
  await page.getByTestId('schedule-save').click();
  await write;
}

test.describe('Scheduled reports', () => {
  test.beforeEach(async ({ page }) => {
    await skipSetupWizard(page);
  });

  test('a viewer sees no way to change a schedule', async ({ page }) => {
    await page.route('**/api/v1/users/me', (route) =>
      route.fulfill({ json: { username: 'reader', role: 'viewer', isActive: true } }),
    );
    await page.route('**/api/v1/report-schedules', (route) =>
      route.fulfill({
        json: {
          schedules: [
            {
              id: 's1',
              name: 'Monday summary',
              template: 'executive',
              format: 'pdf',
              schedule: { frequency: 'weekly', dayOfWeek: 1, hour: 6, minute: 0, timezone: 'UTC' },
              enabled: true,
              language: 'en',
              createdAt: '2026-10-08T00:00:00Z',
              updatedAt: '2026-10-08T00:00:00Z',
            },
          ],
        },
      }),
    );
    await openReports(page);

    await expect(page.getByTestId('schedule-row')).toContainText('Monday at 06:00 (UTC)');
    await expect(page.getByTestId('schedule-new')).toHaveCount(0);
    await expect(page.getByTestId('schedule-edit-s1')).toHaveCount(0);
    await expect(page.getByTestId('schedule-delete-s1')).toHaveCount(0);
  });

  test('an unlicensed daemon refuses the save itself', async ({ page }) => {
    await openReports(page);

    await page.getByTestId('schedule-new').click();
    await page.getByTestId('schedule-name').fill('Weekly summary');
    await save(page);
    await expect(page.getByTestId('schedule-error')).toBeVisible();
    await expect(page.getByTestId('schedule-editor')).toBeVisible();
  });
});
