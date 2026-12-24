import { expect } from '@playwright/test';
import { closeOverlays, crawlPage, guard, RAIL_PAGES } from './helpers/crawl';
import { recordFeedback } from './helpers/feedback';
import { test } from './helpers/own-daemon';

/**
 * The ui-sweep crawl on a Pro trial (§29), where the pages the Free crawl sees
 * behind their upgrade notice are live. The daemon belongs to this worker, so
 * the crawl also presses what ui-sweep.spec.ts leaves alone: the controls that
 * start work or change stored state. Each press has to show something, so an
 * action that gives no feedback fails here by name.
 */

/** A speed test needs a server to measure against: speedtest.spec.ts has one. */
const NOT_PRESSED = /speed ?test/i;

/** Asks for the password again: the refusal is what opens the dialog. */
const STEP_UP = [
  'response: 403 POST /api/v1/auth/totp/setup',
  'response: 403 POST /api/v1/auth/webauthn/register/begin',
];

test.beforeEach(async ({ page }) => {
  await page.emulateMedia({ reducedMotion: 'reduce' });
  await page.setViewportSize({ width: 1440, height: 900 });
  // The Internet preset traces for a hop limit's worth of seconds where nothing
  // answers, and a test has no business there: the daemon traces its own host.
  await page.route('**/api/v1/path/path', (route) =>
    route.continue({
      postData: { ...route.request().postDataJSON(), destination: '127.0.0.1' },
    }),
  );
});

for (const railId of RAIL_PAGES) {
  test(`every action on a Pro /${railId} works and shows it`, async ({ page, trial }) => {
    test.setTimeout(5 * 60_000);
    const problems = guard(page);
    const { around, silent } = recordFeedback(
      page,
      () => trial.daemon.nextClientAddress(),
      () => closeOverlays(page),
    );
    await crawlPage(page, `/${railId}`, { presses: (kind) => !NOT_PRESSED.test(kind), around });
    expect.soft(silent, 'actions that show nothing').toEqual([]);
    expect(problems.filter((problem) => !STEP_UP.includes(problem))).toEqual([]);
  });
}
