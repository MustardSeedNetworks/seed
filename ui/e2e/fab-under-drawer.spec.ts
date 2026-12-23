import { AUTH_STORAGE_STATE } from '@mustardseednetworks/ui-shared/e2e/auth';
import { expect, type Page } from '@playwright/test';
import { test } from './fixtures';
import { revealSidebar, sidebarSettingsButton } from './helpers/auth';

/**
 * The run button stays under an open drawer. It used to float above Settings,
 * where a click meant for a row's Revoke started a test run.
 */

test.use({ storageState: AUTH_STORAGE_STATE });

/** Opens Settings and returns the middle of the run button, now behind it. */
async function openSettingsOverRunButton(page: Page): Promise<{ x: number; y: number }> {
  await page.goto('/link');
  const run = page.getByTestId('fab-run-all-tests');
  await expect(run).toHaveAttribute('data-run-status', 'idle');
  await revealSidebar(page);
  await sidebarSettingsButton(page).click();
  await expect(page.getByTestId('settings-drawer')).toBeVisible();
  const box = await run.boundingBox();
  if (!box) throw new Error('the run button has no box');
  return { x: box.x + box.width / 2, y: box.y + box.height / 2 };
}

/** Counts every start, however quickly the run settles. */
async function countRuns(page: Page): Promise<() => Promise<number>> {
  const run = await page.getByTestId('fab-run-all-tests').elementHandle();
  const count = await page.evaluateHandle((button) => {
    const seen = { runs: 0 };
    new MutationObserver(() => {
      if (button?.getAttribute('data-running') === 'true') seen.runs += 1;
    }).observe(button as Element, { attributeFilter: ['data-running'] });
    return seen;
  }, run);
  return () => page.evaluate((seen) => seen.runs, count);
}

test('a click on Settings does not reach the run button behind it', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 844 });
  const { x, y } = await openSettingsOverRunButton(page);
  const runs = await countRuns(page);
  await page.mouse.click(x, y);
  expect(await runs()).toBe(0);
  await page.keyboard.press('Escape');
  await expect(page.getByTestId('settings-drawer')).toBeHidden();

  // The same point starts a run once the drawer is closed.
  await page.mouse.click(x, y);
  await expect.poll(runs).toBe(1);
});

test.describe('on a phone', () => {
  test.use({ hasTouch: true, viewport: { width: 390, height: 844 } });

  test('a tap on Settings does not reach the run button behind it', async ({ page }) => {
    const { x, y } = await openSettingsOverRunButton(page);
    const runs = await countRuns(page);
    await page.touchscreen.tap(x, y);
    await expect(page.getByTestId('settings-drawer')).toBeVisible();
    expect(await runs()).toBe(0);
  });
});
