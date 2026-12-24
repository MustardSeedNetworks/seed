import { AUTH_STORAGE_STATE } from '@mustardseednetworks/ui-shared/e2e/auth';
import { expect } from '@playwright/test';
import { test } from './fixtures';
import { crawlPage, guard, RAIL_PAGES } from './helpers/crawl';

/**
 * Every page, every control (owner, 2026-12-09, §29: "every page gets an
 * automated click-every-control E2E, so a broken button can't ship"). The
 * pattern is niac-go's ui-sweep.spec.ts (niac-go#3428).
 *
 * Every page is crawled twice: here with the daemon idle, and in
 * busy-crawl.spec.ts with work in flight, as niac-go crawls with its simulation
 * stopped and running. Pages come from the rail, not a list kept here, so a
 * page added without coverage fails the first test. On each page every visible control in the
 * page body is clicked once per kind, and the guard fails the test on the
 * error boundary, an uncaught exception, a console error, or any 4xx/5xx not
 * listed as expected.
 *
 * The suite shares one daemon and one signed-in session across workers, so
 * the crawl never presses a control that starts work on the host, changes
 * stored state or ends the session: those have their own specs. The rail
 * footer (help, settings, theme, collapse) is driven by app.shell.test.tsx,
 * Sidebar.stories.tsx and settings.spec.ts.
 */

test.use({ storageState: AUTH_STORAGE_STATE });

// Not disableAnimations(): the <style> it injects is refused by the daemon's
// `style-src 'self'` policy and reported as a console error, which this guard
// counts. Reduced motion is the operator-reachable way to the same end.
test.beforeEach(async ({ page }) => {
  await page.emulateMedia({ reducedMotion: 'reduce' });
  await page.setViewportSize({ width: 1440, height: 900 });
});

test('the rail lists exactly the pages this sweep covers', async ({ page }) => {
  await page.goto('/dashboard');
  const rail = page.getByTestId('sidebar-desktop');
  await expect(rail.locator('[data-testid^="sidebar-nav-"]').first()).toBeVisible();
  const ids = await rail
    .locator('[data-testid^="sidebar-nav-"]')
    .evaluateAll((items) => items.map((item) => item.getAttribute('data-testid') ?? ''));
  expect(ids.map((id) => id.replace(/^sidebar-nav-/, ''))).toEqual(RAIL_PAGES);
});

for (const railId of RAIL_PAGES) {
  test(`every control on /${railId} works with the daemon idle`, async ({ page }) => {
    test.setTimeout(5 * 60_000);
    const problems = guard(page);
    await crawlPage(page, `/${railId}`);
    expect(problems).toEqual([]);
  });
}

test('the page help button opens help for that page and Escape closes it', async ({ page }) => {
  const problems = guard(page);
  await page.goto('/alerts');
  await page.getByTestId('page-header-help-button').click();
  const drawer = page.getByTestId('help-drawer');
  await expect(drawer).toBeVisible();
  await expect(drawer.getByRole('heading', { name: 'Alerts', exact: true })).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(drawer).toBeHidden();
  await expect(page.getByTestId('page-header-help-button')).toBeFocused();
  expect(problems).toEqual([]);
});

/**
 * The action a page exists for, where it has one, is on screen without
 * scrolling (§29). Pages without a single primary action (a dashboard, a list
 * of results) are not listed.
 */
const PRIMARY_ACTIONS: Record<string, string> = {
  autotest: 'autotest-run',
  path: 'discovery-scan-button',
  performance: 'health-check-run',
  security: 'discovery-scan-button',
  'polling-targets': 'target-add',
  lifecycle: 'lifecycle-import',
  ipam: 'scope-add',
};

test('each page shows its primary action without scrolling', async ({ page }) => {
  for (const [railId, testId] of Object.entries(PRIMARY_ACTIONS)) {
    await page.goto(`/${railId}`);
    await expect(page.getByTestId(testId), `${testId} on /${railId}`).toBeInViewport({
      ratio: 1,
    });
  }
});
