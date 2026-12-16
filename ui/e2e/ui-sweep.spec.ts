import { expect, type Locator, type Page, type Request, test } from '@playwright/test';

import { AUTH_STORAGE_STATE } from './helpers/auth';

/**
 * Every page, every control (owner, 2026-12-09, §29: "every page gets an
 * automated click-every-control E2E, so a broken button can't ship"). The
 * pattern is niac-go's ui-sweep.spec.ts (niac-go#3428).
 *
 * Pages come from the rail, not a list kept here, so a page added without
 * coverage fails the first test. On each page every visible control in the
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

/** Every route in the rail. A new page fails here until the sweep covers it. */
const RAIL_PAGES = [
  'dashboard',
  'alerts',
  'link',
  'network',
  'wifi',
  'autotest',
  'path',
  'performance',
  'security',
  'polling-targets',
  'device-configs',
  'lifecycle',
  'topology',
  'interfaces',
  'flows',
  'ip-sla',
  'ipam',
  'reports',
  'logs',
];

/**
 * Controls the crawl does not press: they start a test or scan on the host,
 * write settings or records, sign out, delete, or save a file. Each is driven
 * by its own spec.
 */
const NOT_CRAWLED =
  /\b(start|run|stop|cancel|scan|discover|capture|test|trace|ping|probe|poll|save|apply|add|create|new|import|upload|export|download|delete|remove|clear|reset|restart|revoke|mint|acknowledge|ack|resolve|dismiss|mute|snooze|schedule|send|sign out|log ?out|enable|disable|retry|refresh|backup|restore|install|claim|approve|deny|set ?up|enrol|enroll|register|passkey|password|rotate|change)\b/i;

/**
 * The page header's help button opens a drawer whose body loads on demand, a
 * beat after the click: the crawl would race it. Its own test is below.
 */
const OWN_TEST = 'page-header-help-button';

const CONTROLS =
  'button:visible, [role="tab"]:visible, a[href]:visible, [role="switch"]:visible, summary:visible';

/** Responses expected to fail, matched on "<status> <METHOD> <path>". */
const ALLOWED_FAILURES = [
  // A Free install opens the Pro-only event stream and draws a 422 on every
  // page (#4149). Named here until that fix lands, then removed.
  /^422 GET \/api\/v1\/events$/,
];

/** Everything that went wrong on the page since the guard was set. */
function guard(page: Page): string[] {
  const problems: string[] = [];
  const where = () => new URL(page.url()).pathname;
  page.on('pageerror', (error) => problems.push(`uncaught on ${where()}: ${error.message}`));
  page.on('console', (message) => {
    // A failed response is reported once, by the response handler below.
    if (message.type() === 'error' && !message.text().startsWith('Failed to load resource')) {
      problems.push(`console on ${where()}: ${message.text()}`);
    }
  });
  page.on('response', (response) => {
    if (response.status() < 400) return;
    const { pathname } = new URL(response.url());
    const line = `${response.status()} ${response.request().method()} ${pathname}`;
    if (!ALLOWED_FAILURES.some((pattern) => pattern.test(line))) problems.push(`response: ${line}`);
  });
  return problems;
}

async function expectPageAlive(page: Page, where: string) {
  await expect(
    page.getByTestId('error-boundary-fallback'),
    `error boundary on ${where}`,
  ).toHaveCount(0);
  await expect(page.locator('#main-content'), `page body on ${where}`).toBeVisible();
  // A link to a page that does not exist is a dead control. Every page,
  // Not Found included, renders its header, so wait for it after a reload.
  await expect(page.getByTestId('page-header-title'), `page header on ${where}`).toBeVisible();
  await expect(page.getByTestId('not-found-page'), `Not Found page on ${where}`).toHaveCount(0);
}

/**
 * A stable name per kind of control: rows repeat one control per device or
 * file, so an address, host name or number does not make a new kind. Null
 * when the control went away while it was being read (a list re-rendered).
 */
async function controlKind(control: Locator): Promise<string | null> {
  try {
    const testId = (await control.getAttribute('data-testid', { timeout: 2000 })) ?? '';
    const name =
      (await control.getAttribute('aria-label', { timeout: 2000 })) ??
      (await control.textContent({ timeout: 2000 })) ??
      '';
    const generic = (text: string) =>
      text
        .replace(/\b\d{1,3}(\.\d{1,3}){3}(\/\d+)?\b/g, 'ADDR')
        .replace(/\b[0-9a-f]{2}(:[0-9a-f]{2}){5}\b/gi, 'MAC')
        .replace(/\d+/g, 'N')
        .replace(/\s+/g, ' ')
        .trim();
    return `${generic(testId)}|${generic(name)}`;
  } catch {
    return null;
  }
}

/**
 * Close whatever the last click opened. A focused control's tooltip takes the
 * first Escape (WCAG 1.4.13), so a dialog or drawer can need a second. A
 * dialog that a few Escapes do not close fails here, by name.
 */
async function closeOverlays(page: Page) {
  const open = page.getByRole('dialog').filter({ visible: true });
  // Checked and closed as one retried step: a drawer whose chunk loads on
  // demand (settings) can become visible just after a first count of none,
  // and would then never be sent an Escape.
  await expect(async () => {
    for (let attempt = 0; attempt < 3 && (await open.count()) > 0; attempt++) {
      await page.keyboard.press('Escape');
    }
    expect(await open.count()).toBe(0);
  }, 'a dialog Escape does not close').toPass({ timeout: 10_000 });
}

/**
 * Requests the page has in flight, the event stream aside. Leaving a page
 * mid-request makes WebKit reject the fetch ("Load failed"), which the page
 * logs as an error the crawl caused rather than found.
 */
function trackRequests(page: Page): () => number {
  const inFlight = new Set<Request>();
  const done = (request: Request) => inFlight.delete(request);
  page.on('request', (request) => {
    if (request.resourceType() !== 'eventsource') inFlight.add(request);
  });
  page.on('requestfinished', done);
  page.on('requestfailed', done);
  return () => inFlight.size;
}

/**
 * Open the page and wait until its controls stop appearing: cards load after
 * the header, so a count taken at once misses most of the page.
 */
async function openSettled(page: Page, path: string) {
  await page.goto(path);
  await expect(page.getByTestId('page-header-title')).toBeVisible();
  const controls = page.locator('#main-content').locator(CONTROLS);
  let last = -1;
  await expect
    .poll(
      async () => {
        const count = await controls.count();
        const settled = count === last;
        last = count;
        return settled;
      },
      { message: `controls on ${path} settle`, intervals: [500], timeout: 15_000 },
    )
    .toBe(true);
}

/** Click each kind of control in the page body once and check the page survives it. */
async function crawlPage(page: Page, path: string) {
  const inFlight = trackRequests(page);
  await openSettled(page, path);
  await expectPageAlive(page, `${path} load`);
  const controls = page.locator('#main-content').locator(CONTROLS);
  const pressed = new Set<string>();
  // Counted on every pass: a click can add controls (an editor, an expanded row).
  for (let index = 0; index < (await controls.count()); index++) {
    const control = controls.nth(index);
    const kind = await controlKind(control);
    if (kind === null) continue;
    if (
      pressed.has(kind) ||
      kind.startsWith(OWN_TEST) ||
      NOT_CRAWLED.test(kind) ||
      (await control.isDisabled({ timeout: 2000 }))
    )
      continue;
    if ((await control.getAttribute('download', { timeout: 2000 })) !== null) continue;
    // A Pro page shows its sample behind the upgrade notice, inert on purpose.
    if (await control.evaluate((element) => element.closest('[inert]') !== null)) continue;
    const href = await control.getAttribute('href', { timeout: 2000 });
    if (href && /^(https?|mailto|tel):/.test(href)) continue;
    pressed.add(kind);
    // A drawer whose body loads on demand (help, settings) can mount after the
    // previous pass closed what was open and land over this control. Then it
    // is closed and the click made again; any other refusal still fails.
    await control.click({ timeout: 10_000 }).catch(async (error: unknown) => {
      if ((await page.getByRole('dialog').filter({ visible: true }).count()) === 0) throw error;
      await closeOverlays(page);
      await control.click({ timeout: 10_000 });
    });
    await expectPageAlive(page, `${path} after "${kind}"`);
    await closeOverlays(page);
    // A link took the page elsewhere: let it finish loading, then come back
    // before counting again.
    if (new URL(page.url()).pathname !== path) {
      await expect
        .poll(inFlight, { message: `requests on ${page.url()} finish`, timeout: 15_000 })
        .toBe(0);
      await openSettled(page, path);
    }
  }
  expect(pressed.size, `controls pressed on ${path}`).toBeGreaterThan(0);
}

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
  test(`every control on /${railId} works`, async ({ page }) => {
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
