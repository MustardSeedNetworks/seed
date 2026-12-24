import { AUTH_STORAGE_STATE, loginViaApi } from '@mustardseednetworks/ui-shared/e2e/auth';
import { type APIRequestContext, expect } from '@playwright/test';
import { test } from './fixtures';
import { TEST_CREDENTIALS } from './helpers/auth';
import { crawlPage, guard, RAIL_PAGES } from './helpers/crawl';

/**
 * ui-sweep.spec.ts's crawl of every page and control, with work in flight. It
 * is the suite's longest run of tests in one worker, and has a file of its own
 * so that a shard starts it early: started last, it runs on alone.
 */

test.use({ storageState: AUTH_STORAGE_STATE });

// One capture for the whole crawl, in one worker: a start per page would
// spend the rate-limit bucket four times over. A failed page still lets
// the rest run, in a new worker with a capture of its own.
test.describe.configure({ mode: 'default' });

test.beforeEach(async ({ page }) => {
  await page.emulateMedia({ reducedMotion: 'reduce' });
  await page.setViewportSize({ width: 1440, height: 900 });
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

let capture: { request: APIRequestContext; id: string } | undefined;

// Its own session, so the capture is stopped even when a page under test signed
// the worker's session out, and its own client address, so the start neither
// waits on nor spends the rate-limit bucket of the worker's other specs.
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

for (const railId of RAIL_PAGES) {
  test(`every control on /${railId} works with the daemon running`, async ({ page }) => {
    test.setTimeout(5 * 60_000);
    const problems = guard(page);
    await crawlPage(page, `/${railId}`);
    expect(problems).toEqual([]);
    // A capture that ended early would have made this the idle crawl.
    const state = capture && (await jobState(capture.request, capture.id));
    expect(state, 'the work in flight').toBe('running');
  });
}
