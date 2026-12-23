import { expect, type Locator, type Page, type Request } from '@playwright/test';
import { sidebarSettingsButton } from './helpers/auth';
import { controlKind, guard } from './helpers/crawl';
import { recordFeedback } from './helpers/feedback';
import { confirmedHeaders, test } from './helpers/own-daemon';

/**
 * Press every action in the Settings drawer once, on a Pro trial, and check
 * that it shows something and breaks nothing. A press that opens a dialog (a
 * password step-up, a confirmation) is left there: Escape closes it, so
 * nothing changes the host's network settings.
 */

const TABS = ['General', 'Network & Discovery', 'Tests', 'Alert delivery', 'Account', 'About'];

const PASSWORD = 'Seed-E2E-Sweep-Passphrase-2026!'; // gitleaks:allow — test fixture, for the account this spec creates

/** Pressed by the spec named, against the answer it needs. */
const PRESSED_ELSEWHERE = [
  /^update-/, // update-settings.spec.ts
  /^eox-feed-save/, // lifecycle.spec.ts
  /^integration-(meraki|paloalto)-save/, // vendor-integrations.spec.ts
  /^account-sign-out/, // ends the session; auth-complete.spec.ts signs out
  /^\|Help: /, // opens a tooltip, which the recorder leaves out
];

/** Asks for the password again: the refusal is what opens the dialog. */
const STEP_UP = [
  /^response: 403 POST \/api\/v1\/network\/mtu$/,
  // The user this spec adds, and those other specs on this daemon left.
  /^response: 403 PATCH \/api\/v1\/users\/[^/]+$/,
];

const CONTROLS =
  'button:visible, [role="switch"]:visible, input[type="checkbox"], input[type="radio"], select:visible, a[href]:visible, summary:visible';

async function openTab(page: Page, tab: string): Promise<Locator> {
  const drawer = page.getByTestId('settings-drawer');
  if (!(await drawer.isVisible())) await sidebarSettingsButton(page).click();
  await drawer.getByRole('tab', { name: tab }).click();
  return drawer.getByRole('tabpanel');
}

/**
 * What the presses asked the daemon. `answered` waits for the end of a press:
 * its requests are answered, one that follows another included, and a refusal
 * has opened its password prompt. `saved` waits for the edits, which are sent
 * a moment after the last one.
 */
function trackRequests(page: Page) {
  const running = new Set<Request>();
  let lastWrite = Date.now();
  let refused = false;
  page.on('request', (request) => {
    if (!['fetch', 'xhr'].includes(request.resourceType())) return;
    running.add(request);
    if (request.method() !== 'GET') lastWrite = Date.now();
  });
  page.on('response', (response) => {
    if (response.status() === 403) refused = true;
  });
  const done = (request: Request) => running.delete(request);
  page.on('requestfinished', done);
  page.on('requestfailed', done);
  // Two frames: the page has drawn the answer and sent what follows from it.
  const drawn = () =>
    page.evaluate(
      () => new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve))),
    );
  return {
    async answered(kind: string) {
      await expect
        .poll(
          async () => {
            await drawn();
            return [...running].map((request) => `${request.method()} ${request.url()}`);
          },
          { message: `what "${kind}" asked is answered`, timeout: 30_000 },
        )
        .toEqual([]);
      if (!refused) return;
      refused = false;
      await expect(
        page.getByTestId('step-up-dialog'),
        `"${kind}" was refused and asks for the password`,
      ).toBeVisible();
    },
    saved: () =>
      expect
        .poll(() => running.size === 0 && Date.now() - lastWrite > 1500, {
          message: 'the last edit is saved',
          timeout: 15_000,
        })
        .toBe(true),
  };
}

/** Close what a press opened over the drawer. */
async function closeAbove(page: Page, kind: string) {
  const dialogs = page.getByRole('dialog').filter({ visible: true });
  await expect(async () => {
    if ((await dialogs.count()) > 1) await page.keyboard.press('Escape');
    expect(await dialogs.count()).toBeLessThanOrEqual(1);
  }, `the dialog "${kind}" opened closes on Escape`).toPass({ timeout: 5000 });
}

/** Press a control the way its kind is used. False when it has nothing to change to. */
async function press(control: Locator): Promise<boolean> {
  const other = await control.evaluate((element) =>
    element instanceof HTMLSelectElement
      ? [...element.options].findIndex((o, i) => i !== element.selectedIndex && !o.disabled)
      : null,
  );
  if (other === null) {
    await control.click({ timeout: 5000 });
    return true;
  }
  // A native menu shows its new value itself.
  if (other >= 0) await control.selectOption({ index: other });
  return false;
}

test.beforeEach(async ({ page }) => {
  await page.emulateMedia({ reducedMotion: 'reduce' });
  await page.setViewportSize({ width: 1440, height: 900 });
});

for (const tab of TABS) {
  test(`every action in Settings, ${tab}, works and shows it`, async ({
    page,
    trial,
    browserName,
  }, testInfo) => {
    test.setTimeout(5 * 60_000);
    page.setDefaultTimeout(30_000);
    // Headless Chromium refuses the clipboard a person's click is granted.
    if (browserName === 'chromium') await page.context().grantPermissions(['clipboard-write']);
    const problems = guard(page);
    const { around, silent } = recordFeedback(page, () => trial.daemon.nextClientAddress());
    const { answered, saved } = trackRequests(page);
    await page.goto('/');
    if (tab === 'Account') {
      // A user besides the administrator, for the actions on one.
      const created = await page.request.post('/api/v1/users', {
        headers: await confirmedHeaders(page.request),
        data: { username: `e2e-sweep-${Date.now()}`, password: PASSWORD, role: 'viewer' },
      });
      expect(created.ok(), await created.text()).toBe(true);
    }
    const panel = await openTab(page, tab);
    const controls = panel.locator(CONTROLS);
    await expect(controls.first()).toBeVisible();
    const pressed = new Set<string>();
    const disabled = new Set<string>();
    for (let index = 0; index < (await controls.count()); index++) {
      const input = controls.nth(index);
      const kind = await controlKind(input);
      if (kind === null || pressed.has(kind)) continue;
      if (PRESSED_ELSEWHERE.some((other) => other.test(kind))) continue;
      if (await input.isDisabled()) {
        disabled.add(kind);
        continue;
      }
      pressed.add(kind);
      const unfolded = (await input.getAttribute('aria-expanded')) === 'true';
      // A drawn checkbox hides its input: the label is what is pressed.
      const label = input.locator('xpath=self::input/ancestor::label');
      const control = (await label.count()) > 0 ? label : input;
      await test.step(`press ${kind}`, () => around(control, kind, () => press(control)));
      await answered(kind);
      await expect(page.getByTestId('error-boundary-fallback'), `after "${kind}"`).toHaveCount(0);
      await closeAbove(page, kind);
      // Leave a section open, so what is in it is pressed next.
      if (unfolded && (await input.getAttribute('aria-expanded')) === 'false') await input.click();
      if (!(await page.getByTestId('settings-drawer').isVisible())) {
        await closeAbove(page, kind);
        await page.keyboard.press('Escape');
        await openTab(page, tab);
        index = -1;
      }
    }
    await saved();
    await testInfo.attach('controls', {
      contentType: 'application/json',
      body: JSON.stringify(
        { pressed: [...pressed], disabled: [...disabled].filter((k) => !pressed.has(k)) },
        null,
        1,
      ),
    });
    expect.soft(silent, 'actions that show nothing').toEqual([]);
    expect(problems.filter((problem) => !STEP_UP.some((refusal) => refusal.test(problem)))).toEqual(
      [],
    );
  });
}
