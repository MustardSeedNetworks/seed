import { expect, type Locator, type Page } from '@playwright/test';
import { closeOverlays, crawlPage, guard, RAIL_PAGES } from './helpers/crawl';
import { test } from './helpers/own-daemon';

/**
 * The ui-sweep crawl on a Pro trial (§29), where the pages the Free crawl sees
 * behind their upgrade notice are live. The daemon belongs to this worker, so
 * the crawl also presses what ui-sweep.spec.ts leaves alone: the controls that
 * start work or change stored state. Each press has to show something, so an
 * action that gives no feedback fails here by name.
 */

/** A speed test measures against a server on the internet. */
const NOT_PRESSED = /speed ?test/i;

/** Asks for the password again: the refusal is what opens the dialog. */
const STEP_UP = [
  'response: 403 POST /api/v1/auth/totp/setup',
  'response: 403 POST /api/v1/auth/webauthn/register/begin',
];

/**
 * Count what the page shows changing: any DOM change but the tooltip that
 * hovering or focusing the control brings up.
 */
async function watchChanges(page: Page): Promise<() => Promise<number>> {
  await page.evaluate(() => {
    const seen = window as unknown as { sweep?: { count: number; observer: MutationObserver } };
    seen.sweep?.observer.disconnect();
    const inTooltip = (node: Node) =>
      Boolean((node instanceof Element ? node : node.parentElement)?.closest('[role="tooltip"]'));
    const state = {
      count: 0,
      observer: new MutationObserver((records) => {
        state.count += records.filter(
          (record) =>
            !inTooltip(record.target) &&
            ![...record.addedNodes, ...record.removedNodes].some(inTooltip),
        ).length;
      }),
    };
    state.observer.observe(document.body, {
      subtree: true,
      childList: true,
      characterData: true,
      attributes: true,
      attributeFilter: [
        'aria-busy',
        'aria-checked',
        'aria-expanded',
        'aria-pressed',
        'aria-selected',
        'aria-sort',
        'class',
        'disabled',
        'hidden',
        'open',
      ],
    });
    seen.sweep = state;
  });
  return () =>
    page.evaluate(
      // A full page load took the counter with it, and is itself feedback.
      () => (window as unknown as { sweep?: { count: number } }).sweep?.count ?? 1,
    );
}

/** The selected tab or filter: pressing it again rightly changes nothing. */
async function isCurrent(control: Locator): Promise<boolean> {
  return control.evaluate(
    (element) =>
      element.getAttribute('aria-selected') === 'true' ||
      element.getAttribute('aria-pressed') === 'true' ||
      element.getAttribute('aria-current') !== null,
  );
}

test.beforeEach(async ({ page }) => {
  await page.emulateMedia({ reducedMotion: 'reduce' });
  await page.setViewportSize({ width: 1440, height: 900 });
});

for (const railId of RAIL_PAGES) {
  test(`every action on a Pro /${railId} works and shows it`, async ({
    page,
    trial,
    browserName,
  }) => {
    test.setTimeout(5 * 60_000);
    // Headless Chromium refuses the clipboard a person's click is granted.
    if (browserName === 'chromium') await page.context().grantPermissions(['clipboard-write']);
    const problems = guard(page);
    const silent: string[] = [];
    let downloads = 0;
    let choosers = 0;
    page.on('download', () => {
      downloads++;
    });
    page.on('filechooser', () => {
      choosers++;
    });
    await crawlPage(page, `/${railId}`, {
      presses: (kind) => !NOT_PRESSED.test(kind),
      around: async (control, kind, press) => {
        const current = await isCurrent(control);
        // A client address per press: the crawl is not testing the rate limit.
        await page.setExtraHTTPHeaders({ 'X-Forwarded-For': trial.daemon.nextClientAddress() });
        // As for the press: a drawer that loads on demand can land over the control.
        await control.hover({ timeout: 10_000 }).catch(async () => {
          await closeOverlays(page);
          await control.hover({ timeout: 10_000 });
        });
        const changes = await watchChanges(page);
        const before = downloads + choosers;
        const from = page.url();
        const pressed = await press();
        if (!pressed || current) return;
        await expect
          .poll(
            async () =>
              (await changes()) > 0 || downloads + choosers > before || page.url() !== from,
            { timeout: 3000 },
          )
          .toBe(true)
          .catch(() => silent.push(kind));
      },
    });
    expect.soft(silent, 'actions that show nothing').toEqual([]);
    expect(problems.filter((problem) => !STEP_UP.includes(problem))).toEqual([]);
  });
}
