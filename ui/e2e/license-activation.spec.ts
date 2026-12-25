import { loginViaApi } from '@mustardseednetworks/ui-shared/e2e/auth';
import { type BrowserContext, expect, type Locator, type Page, test } from '@playwright/test';
import { loginAndAwaitDashboard, openAccountSettings } from './helpers/auth';
import { confirmedHeaders, confirmInDialog, csrfHeader, OwnDaemon } from './helpers/own-daemon';
import { signIn } from './helpers/sign-in';

/**
 * Licence activation end to end: a Free install, a key it refuses, then the
 * Pro trial, with the daemon's own answers behind the page at each step.
 *
 * license-feature-gate.spec.ts stubs GET /api/v1/license to show both sides of
 * the gate. Here nothing is stubbed: `seed license` writes the licence file
 * and the daemon reads it when it starts. A paid key cannot be exercised,
 * because only the key service can sign one.
 */

test.use({ storageState: { cookies: [], origins: [] } });

async function licence(page: Page): Promise<{ tier: string; activated: boolean }> {
  const response = await page.request.get('/api/v1/license');
  expect(response.status()).toBe(200);
  const { tier, activated } = (await response.json()) as { tier: string; activated: boolean };
  return { tier, activated };
}

async function mintStatus(page: Page): Promise<number> {
  const response = await page.request.post('/api/v1/tokens', {
    headers: await confirmedHeaders(page.request),
    data: { name: 'licence-check' },
  });
  return response.status();
}

test('a refused key leaves Seed on Free, and the trial unlocks Pro', async ({
  browser,
  playwright,
}) => {
  test.slow();
  const daemon = await OwnDaemon.create();
  let context: BrowserContext | undefined;
  try {
    await daemon.start(playwright.request);
    context = await browser.newContext({ baseURL: daemon.url, ignoreHTTPSErrors: true });
    await signIn(context);
    const page = await context.newPage();

    expect(await licence(page)).toEqual({ tier: 'Free', activated: false });
    await page.goto('/reports');
    await expect(page.getByTestId('gated-preview')).toBeVisible();
    expect(await mintStatus(page), 'minting a token on Free').toBeGreaterThanOrEqual(400);

    const refused = await daemon.license('activate', '-k', 'AAAA-BBBB-CCCC-DDDD');
    expect(refused.code, refused.output).toBe(1);
    expect(refused.output).toContain('Activation failed');
    expect((await daemon.license('status')).output).toContain('Free');

    const trial = await daemon.license('trial');
    expect(trial.code, trial.output).toBe(0);
    await daemon.stop();
    await daemon.start(playwright.request);
    // Sessions live in memory (D-SEED-132), so a restart signs everyone out.
    await signIn(context);

    expect(await licence(page)).toEqual({ tier: 'Trial', activated: true });
    await page.goto('/reports');
    await expect(page.getByTestId('reports-generate')).toBeVisible();
    await expect(page.getByTestId('gated-preview')).toHaveCount(0);
    expect(await mintStatus(page), 'minting a token on the trial').toBeLessThan(300);

    const removed = await daemon.license('deactivate');
    expect(removed.code, removed.output).toBe(0);
    await daemon.stop();
    await daemon.start(playwright.request);
    await signIn(context);
    expect(await licence(page), 'after the removal').toEqual({ tier: 'Free', activated: false });
    const again = await daemon.license('trial');
    expect(again.code, again.output).toBe(1);
    expect(again.output).toContain('already had a license or a trial');
    await page.goto('/');
    const section = await openLicense(page);
    await expect(section.getByTestId('license-key')).toBeVisible();
    await expect(section.getByTestId('license-trial')).toHaveCount(0);
  } finally {
    await context?.close();
    await daemon.remove();
  }
});

const PASSWORD = 'Seed-E2E-License-Passphrase-2026!'; // gitleaks:allow — test fixture, for the accounts this spec creates

async function openLicense(page: Page): Promise<Locator> {
  await openAccountSettings(page);
  const section = page.getByTestId('license-settings-section');
  const closed = section.getByRole('button', { name: 'License', expanded: false });
  if (await closed.isVisible()) await closed.click();
  return section;
}

/** D-SEED-240: the same from Settings, with the restart offered on the page. */
test('an administrator starts the trial in Settings, and nobody else can', async ({
  browser,
  playwright,
}) => {
  test.slow();
  const daemon = await OwnDaemon.create();
  let context: BrowserContext | undefined;
  try {
    await daemon.start(playwright.request);
    context = await browser.newContext({ baseURL: daemon.url, ignoreHTTPSErrors: true });
    await signIn(context);
    const page = await context.newPage();
    await page.goto('/');

    const section = await openLicense(page);
    await section.getByTestId('license-key').fill('MSN1.half-a-key');
    await section.getByTestId('license-save').click();
    await expect(section.getByTestId('license-error')).toContainText('not a complete license key');

    await section.getByTestId('license-trial').click();
    await expect(section.getByTestId('license-restart')).toContainText('Saved: Trial');
    await expect(section.getByTestId('license-trial')).toHaveCount(0);
    expect(await licence(page), 'before the restart').toEqual({ tier: 'Free', activated: false });

    await section.getByTestId('restart-seed-open').click();
    const reloaded = page.waitForEvent('load', { timeout: 60_000 });
    await page.getByTestId('restart-seed-confirm').click();
    await confirmInDialog(page);
    await reloaded;
    await expect(page.getByTestId('login-title')).toBeVisible();
    await loginAndAwaitDashboard(page);

    expect(await licence(page)).toEqual({ tier: 'Trial', activated: true });
    await expect((await openLicense(page)).getByTestId('license-edition')).toHaveText('Trial');
    expect(await mintStatus(page), 'minting a token on the trial').toBeLessThan(300);

    for (const role of ['operator', 'viewer']) {
      const created = await page.request.post('/api/v1/users', {
        headers: await confirmedHeaders(page.request),
        data: { username: `e2e-${role}`, password: PASSWORD, role },
      });
      expect(created.ok(), await created.text()).toBe(true);
      const other = await playwright.request.newContext({
        baseURL: daemon.url,
        ignoreHTTPSErrors: true,
      });
      await loginViaApi(other, { username: `e2e-${role}`, password: PASSWORD });
      const headers = await csrfHeader(other);
      for (const [path, data] of [
        ['trial', {}],
        ['activate', { licenseKey: 'MSN1.half-a-key' }],
      ] as const) {
        const refused = await other.post(`/api/v1/license/${path}`, { headers, data });
        expect(refused.status(), `${role}, ${path}`).toBe(403);
      }
      await other.dispose();
    }
  } finally {
    await context?.close();
    await daemon.remove();
  }
});
