import { expect, type Page } from '@playwright/test';
import type { ReportSchedulesResponse } from '../src/types/generated/report-schedules-response';
import { setLanguage } from './helpers/language';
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
  await setLanguage(page, 'es');
  await openReports(page);
  await page.getByTestId('schedule-new').click();
  await page.getByTestId('schedule-name').fill('Cierre de mes');
  await save(page);
  await expect(page.getByTestId('schedule-editor')).toHaveCount(0);
  expect(await languages(page)).toEqual(['es']);

  await setLanguage(page, 'en');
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

test('a failed run shows at its schedule in the language of the page', async ({ page }) => {
  test.slow();
  await openReports(page);
  await page.getByTestId('schedule-new').click();
  await page.getByTestId('schedule-name').fill('Nightly');
  await save(page);
  await expect(page.getByTestId('schedule-editor')).toHaveCount(0);

  // A run is due once a day at most, so its end is put into the daemon's answer.
  await page.route('**/api/v1/report-schedules', async (route) => {
    const response = await route.fetch();
    const { schedules } = (await response.json()) as ReportSchedulesResponse;
    await route.fulfill({
      response,
      json: {
        schedules: schedules.map((schedule) => ({
          ...schedule,
          lastRun: '2026-12-01T06:00:00Z',
          lastOutcome: { result: 'failed', reason: 'notWritable', path: '/var/reports' },
        })),
      } satisfies ReportSchedulesResponse,
    });
  });
  const row = page.getByTestId('schedule-row');
  for (const [language, text] of [
    ['es', 'Seed no puede escribir en /var/reports'],
    ['en', 'Seed cannot write to /var/reports'],
  ] as const) {
    await setLanguage(page, language);
    await openReports(page);
    await expect(row).toContainText(text);
  }

  await row.getByRole('button', { name: 'Delete' }).click();
  await expect(row).toHaveCount(0);
});
