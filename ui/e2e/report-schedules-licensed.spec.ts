import { setLanguage } from '@mustardseednetworks/ui-shared/e2e/languageLayout';
import { expect, type Page } from '@playwright/test';
import type { ReportSchedulesResponse } from '../src/types/generated/report-schedules-response';
import { test } from './helpers/own-daemon';

/**
 * Scheduled reports on a daemon with the Pro trial: an operator's schedule is
 * stored, and each reload reads back what was stored.
 */

async function openReports(page: Page): Promise<void> {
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

/** The language of each stored schedule, which its reports are written in. */
async function languages(page: Page): Promise<string[]> {
  const response = await page.request.get('/api/v1/report-schedules');
  expect(response.status()).toBe(200);
  const { schedules } = (await response.json()) as ReportSchedulesResponse;
  return schedules.map(({ language }) => language);
}

test('an operator creates, edits and deletes a schedule', async ({ page }) => {
  // Three loads of /reports; webkit on CI is slow to settle each.
  test.slow();
  await openReports(page);
  await expect(page.getByTestId('schedules-empty')).toBeVisible();

  // A time zone the daemon cannot load is refused with the field named.
  await page.getByTestId('schedule-new').click();
  await page.getByTestId('schedule-name').fill('Month end');
  await page.getByTestId('schedule-frequency').selectOption('monthly');
  await page.getByTestId('schedule-day-of-month').selectOption('28');
  await page.getByTestId('schedule-time').fill('07:30');
  await page.getByTestId('schedule-timezone').fill('Mars/Olympus');
  await save(page);
  await expect(page.getByTestId('schedule-error')).toContainText('unknown timezone');

  await page.getByTestId('schedule-timezone').fill('UTC');
  await save(page);
  await expect(page.getByTestId('schedule-editor')).toHaveCount(0);

  await openReports(page);
  const row = page.getByTestId('schedule-row');
  await expect(row).toHaveCount(1);
  await expect(row).toContainText('Month end');
  await expect(row).toContainText('Day 28 at 07:30 (UTC)');

  // Edit: weekly on Friday, a CSV inventory, paused.
  await row.getByRole('button', { name: 'Edit' }).click();
  await page.getByTestId('schedule-template').selectOption('inventory');
  await page.getByTestId('schedule-format').selectOption('csv');
  await page.getByTestId('schedule-frequency').selectOption('weekly');
  await page.getByTestId('schedule-day-of-week').selectOption('5');
  await page.getByTestId('schedule-enabled').uncheck();
  await save(page);
  await expect(page.getByTestId('schedule-editor')).toHaveCount(0);

  await openReports(page);
  await expect(row).toContainText('Device inventory · CSV');
  await expect(row).toContainText('Friday at 07:30 (UTC)');
  await expect(row).toContainText('Paused');
  expect(await languages(page)).toEqual(['en']);

  // The daemon is the worker's: leave no schedule behind.
  const remove = page.waitForResponse(
    (r) => r.request().method() === 'DELETE' && r.url().includes('/api/v1/report-schedules/'),
  );
  await row.getByRole('button', { name: 'Delete' }).click();
  await remove;
  await expect(page.getByTestId('schedules-empty')).toBeVisible();
});

test('a schedule set up in Spanish stays Spanish when someone edits it in English', async ({
  page,
}) => {
  test.slow();
  await setLanguage(page, 'language', 'es');
  await openReports(page);
  await page.getByTestId('schedule-new').click();
  await page.getByTestId('schedule-name').fill('Cierre de mes');
  await save(page);
  await expect(page.getByTestId('schedule-editor')).toHaveCount(0);
  expect(await languages(page)).toEqual(['es']);

  await setLanguage(page, 'language', 'en');
  await openReports(page);
  const row = page.getByTestId('schedule-row');
  await row.getByRole('button', { name: 'Edit' }).click();
  await page.getByTestId('schedule-enabled').uncheck();
  await save(page);
  await expect(row).toContainText('Paused');
  expect(await languages(page)).toEqual(['es']);

  await row.getByRole('button', { name: 'Delete' }).click();
  await expect(page.getByTestId('schedules-empty')).toBeVisible();
});
