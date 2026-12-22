import { type BrowserContext, expect, type Page, test } from '@playwright/test';
import { confirmedHeaders, OwnDaemon } from './helpers/own-daemon';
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
  } finally {
    await context?.close();
    await daemon.remove();
  }
});
