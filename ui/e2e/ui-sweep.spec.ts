import { AUTH_STORAGE_STATE, loginViaApi } from '@mustardseednetworks/ui-shared/e2e/auth';
import { type APIRequestContext, expect } from '@playwright/test';
import { test } from './fixtures';
import { TEST_CREDENTIALS } from './helpers/auth';
import { crawlPage, guard, RAIL_PAGES } from './helpers/crawl';

/**
 * Every page, every control (owner, 2026-12-09, §29: "every page gets an
 * automated click-every-control E2E, so a broken button can't ship"). The
 * pattern is niac-go's ui-sweep.spec.ts (niac-go#3428).
 *
 * Every page is crawled twice: with the daemon idle, and with work in flight
 * (a packet capture, see CAPTURE), as niac-go crawls with its simulation
 * stopped and running. Pages come from the rail, not a list kept here, so a
 * page added without coverage fails the first test. On each page every visible control in the
 * page body is clicked once per kind, and the guard fails the test on the
 * error boundary, an uncaught exception, a console error, or any 4xx/5xx not
 * listed as expected.
 *
 * The suite shares one daemon and one signed-in session across workers, so
 * the crawl never presses a control that starts work on the host, changes
 * stored state or ends the session: those have their own specs. The rail
 * footer (help, settings, theme, collapse) is driven by theme-and-help.spec.ts,
 * settings.spec.ts and navigation-layout.spec.ts.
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

/**
 * The work in flight for the running crawl: a packet capture on the daemon's
 * interface (lo in the suite), which runs without hardware and reports its
 * progress to every open job stream while it runs. It records only
 * connection openings, so the whole crawl stays far under the capture's
 * 64 MiB cap and the capture is still running when the last page is clicked.
 */
const CAPTURE = { filter: 'tcp[tcpflags] & tcp-syn != 0', durationSeconds: 900 };

/** The job's state, and why it ended when it has. */
async function jobState(request: APIRequestContext, id: string): Promise<string> {
  const response = await request.get(`/api/v1/jobs/${id}`);
  expect(response.ok(), `GET /api/v1/jobs/${id}`).toBe(true);
  const job = (await response.json()) as { state: string; error?: string };
  return job.error ? `${job.state}: ${job.error}` : job.state;
}

async function csrfToken(request: APIRequestContext): Promise<string> {
  const response = await request.get('/api/v1/auth/csrf');
  expect(response.ok(), 'GET /api/v1/auth/csrf').toBe(true);
  return ((await response.json()) as { token: string }).token;
}

/**
 * Start the capture and wait until it holds the interface. POST /jobs shares
 * the daemon's 5-per-minute bucket with every rate-limited route, and specs
 * the worker ran before may have spent it, so a 429 is waited out.
 */
async function startCapture(request: APIRequestContext): Promise<string> {
  let id = '';
  await expect(async () => {
    const response = await request.post('/api/v1/jobs', {
      headers: { 'X-CSRF-Token': await csrfToken(request) },
      data: { kind: 'packet-capture', params: CAPTURE },
    });
    expect(response.status(), await response.text()).toBe(201);
    ({ id } = (await response.json()) as { id: string });
  }, 'start the packet capture').toPass({ intervals: [15_000], timeout: 90_000 });
  await expect
    .poll(() => jobState(request, id), { message: 'the packet capture runs' })
    .toBe('running');
  return id;
}

for (const state of ['idle', 'running'] as const) {
  test.describe(`with the daemon ${state}`, () => {
    let capture: { request: APIRequestContext; id: string } | undefined;

    if (state === 'running') {
      // One capture for the whole crawl, in one worker: a start per page would
      // spend the rate-limit bucket four times over. A failed page still lets
      // the rest run, in a new worker with a capture of its own.
      test.describe.configure({ mode: 'default' });

      // Its own session, so the capture is stopped even when a page under
      // test signed the worker's session out, and its own client address, so
      // the start neither waits on nor spends the rate-limit bucket of the
      // worker's other specs.
      test.beforeAll(async ({ playwright }, testInfo) => {
        test.setTimeout(150_000);
        const { baseURL, ignoreHTTPSErrors } = testInfo.project.use;
        const request = await playwright.request.newContext({
          baseURL,
          ignoreHTTPSErrors,
          extraHTTPHeaders: { 'X-Forwarded-For': `198.51.100.${100 + testInfo.parallelIndex}` },
        });
        await loginViaApi(request, TEST_CREDENTIALS);
        capture = { request, id: await startCapture(request) };
      });

      test.afterAll(async () => {
        if (!capture) return;
        const { request, id } = capture;
        const response = await request.delete(`/api/v1/jobs/${id}`, {
          headers: { 'X-CSRF-Token': await csrfToken(request) },
        });
        expect(response.status(), `DELETE /api/v1/jobs/${id}`).toBe(202);
        await request.dispose();
      });
    }

    for (const railId of RAIL_PAGES) {
      test(`every control on /${railId} works`, async ({ page }) => {
        test.setTimeout(5 * 60_000);
        const problems = guard(page);
        await crawlPage(page, `/${railId}`);
        expect(problems).toEqual([]);
        // A capture that ended early would have made this the idle crawl.
        if (capture) {
          expect(await jobState(capture.request, capture.id), 'the work in flight').toBe('running');
        }
      });
    }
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
