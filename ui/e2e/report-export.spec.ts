import { readFile } from 'node:fs/promises';
import { expect } from '@playwright/test';
import { test } from './helpers/own-daemon';

/** A report generated from the page, downloaded as the PDF it says it is, then deleted. */
test('a generated report downloads as a PDF and can be deleted', async ({ page }) => {
  await page.goto('/reports');
  const rows = page.getByTestId('report-row');
  await expect(page.getByTestId('reports-generate')).toBeVisible();

  const generated = page.waitForResponse('**/api/v1/reports/generate');
  await page.getByTestId('reports-generate').click();
  const { id } = (await (await generated).json()) as { id: string };

  const link = page.getByTestId(`report-download-${id}`);
  // The page reads the list once after generating, so a report that takes
  // longer shows its link only on a reload (seed#4365).
  await expect(async () => {
    await page.reload();
    await expect(link).toBeVisible({ timeout: 2_000 });
  }).toPass({ timeout: 30_000 });
  const downloading = page.waitForEvent('download');
  await link.click();
  const download = await downloading;
  expect(download.suggestedFilename()).toMatch(/\.pdf$/);
  const file = await readFile(await download.path());
  expect(file.subarray(0, 5).toString()).toBe('%PDF-');
  expect(file.subarray(-16).toString(), 'the file is whole').toContain('%%EOF');

  await page.getByTestId(`report-delete-${id}`).click();
  await expect(rows.filter({ has: link })).toHaveCount(0);
  expect((await page.request.get(`/api/v1/reports/${id}/download`)).status()).toBe(404);
});
