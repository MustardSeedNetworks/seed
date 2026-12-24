import { expect, type Locator, type Page, type Request } from '@playwright/test';

/**
 * The click-every-control crawl, shared by ui-sweep.spec.ts (the suite's Free
 * daemon) and ui-sweep-pro.spec.ts (a daemon of its own on a Pro trial).
 */

/** Every route in the rail. A new page fails here until the sweep covers it. */
export const RAIL_PAGES = [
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
  'windows-inventory',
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

/** Everything that went wrong on the page since the guard was set. */
export function guard(page: Page): string[] {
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
    problems.push(`response: ${response.status()} ${response.request().method()} ${pathname}`);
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
  await expect(page.getByTestId('not-found'), `Not Found page on ${where}`).toHaveCount(0);
}

/**
 * A stable name per kind of control: rows repeat one control per device or
 * file, so an address, host name or number does not make a new kind. Null
 * when the control went away while it was being read (a list re-rendered).
 */
export async function controlKind(control: Locator): Promise<string | null> {
  try {
    const testId = (await control.getAttribute('data-testid', { timeout: 2000 })) ?? '';
    const name =
      (await control.getAttribute('aria-label', { timeout: 2000 })) ??
      // A checkbox or menu is named by its label.
      (await control.evaluate(
        (element) =>
          (element as HTMLInputElement).labels?.[0]?.textContent ?? element.textContent ?? '',
      ));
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
export async function closeOverlays(page: Page) {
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
function trackRequests(page: Page): () => string[] {
  const inFlight = new Set<Request>();
  const done = (request: Request) => inFlight.delete(request);
  page.on('request', (request) => {
    if (request.resourceType() !== 'eventsource') inFlight.add(request);
  });
  page.on('requestfinished', done);
  page.on('requestfailed', done);
  return () =>
    [...inFlight].map((request) => `${request.method()} ${new URL(request.url()).pathname}`);
}

/**
 * Wait for the end of a press: what it asked is answered and drawn. A write
 * first fetches its CSRF token, so none in flight counts only once the page
 * has had two frames to send what follows.
 */
async function answered(page: Page, inFlight: () => string[], kind: string) {
  await expect
    .poll(
      async () => {
        const before = inFlight();
        await page.evaluate(
          () =>
            new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve))),
        );
        return [...before, ...inFlight()];
      },
      { message: `what "${kind}" asked is answered`, timeout: 30_000 },
    )
    .toEqual([]);
}

/**
 * Wait until the page's controls stop appearing: cards load after the header,
 * so a count taken at once misses most of the page, and the requests a card
 * makes start only once it has mounted.
 */
async function settle(page: Page, where: string) {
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
      { message: `controls on ${where} settle`, intervals: [500], timeout: 15_000 },
    )
    .toBe(true);
}

async function openSettled(page: Page, path: string) {
  await page.goto(path);
  await settle(page, path);
}

/** What a crawl presses, and how it presses it. */
interface CrawlOptions {
  /** Whether to press a kind of control. By default, all but NOT_CRAWLED. */
  presses?: (kind: string) => boolean;
  /**
   * Runs one press of a control, so a caller can prepare it and check its
   * effect. The press answers false when the control was no longer there to press.
   */
  around?: (control: Locator, kind: string, press: () => Promise<boolean>) => Promise<void>;
}

/** Click each kind of control in the page body once and check the page survives it. */
export async function crawlPage(
  page: Page,
  path: string,
  {
    presses = (kind) => !NOT_CRAWLED.test(kind),
    around = async (_control, _kind, press) => {
      await press();
    },
  }: CrawlOptions = {},
) {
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
      !presses(kind) ||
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
    await around(control, kind, async () => {
      try {
        await control.click({ timeout: 10_000 });
      } catch (error) {
        // Work an earlier press started can disable the control in between, or
        // put another in its place: it is pressed when the crawl next meets it.
        if ((await controlKind(control)) !== kind || (await control.isDisabled())) {
          pressed.delete(kind);
          return false;
        }
        if ((await page.getByRole('dialog').filter({ visible: true }).count()) === 0) throw error;
        await closeOverlays(page);
        await control.click({ timeout: 10_000 });
      }
      return true;
    });
    // The answer can take controls away (Save closes the dashboard's
    // editor), so the next one is looked for once the page has drawn it.
    await answered(page, inFlight, kind);
    await expectPageAlive(page, `${path} after "${kind}"`);
    await closeOverlays(page);
    // A link took the page elsewhere: let it finish loading, then come back
    // before counting again. Its cards mount, and start their requests, after
    // its header, so a count of none taken before they mount says nothing.
    if (new URL(page.url()).pathname !== path) {
      await settle(page, page.url());
      await expect
        .poll(inFlight, { message: `requests on ${page.url()} finish`, timeout: 15_000 })
        .toEqual([]);
      await openSettled(page, path);
    }
  }
  expect(pressed.size, `controls pressed on ${path}`).toBeGreaterThan(0);
}
