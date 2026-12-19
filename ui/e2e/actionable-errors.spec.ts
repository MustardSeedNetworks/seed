import { skipSetupWizard } from '@mustardseednetworks/ui-shared/e2e/auth';
import { expect, type Locator, type Page } from '@playwright/test';
import { test } from './fixtures';
import { sidebarSettingsButton, TEST_CREDENTIALS } from './helpers/auth';

/**
 * Failed primary actions render the API's {message, hint, requestId} inline
 * and keep it on screen until the operator acts again. Each failure is
 * fulfilled at the network edge with the apierr body the daemon sends, so the
 * test pins the contract between that body and what the operator reads.
 */

const STAYS_VISIBLE_MS = 3000;

// The page's clock is installed before it loads, so `runFor` can fire every
// timer a self-clearing message would set, at once, instead of the test
// waiting the time out.
test.beforeEach(async ({ page }) => {
  await page.clock.install();
});

interface ApiErrBody {
  code: string;
  message: string;
  hint: string;
  requestId: string;
  field?: string;
  retryAfter?: number;
}

const PRO_LICENCE = {
  tier: 'Pro',
  tierValue: 2,
  isTrialMode: false,
  canMintTokens: true,
  activated: true,
  features: ['path_analysis'],
};

async function fail(
  page: Page,
  url: string | RegExp,
  method: string,
  status: number,
  body: ApiErrBody,
  headers: Record<string, string> = {},
): Promise<void> {
  await page.route(url, (route) => {
    if (route.request().method() !== method) {
      return route.fallback();
    }
    return route.fulfill({ status, json: body, headers });
  });
}

async function expectInlineError(
  error: Locator,
  page: Page,
  body: Pick<ApiErrBody, 'message' | 'hint' | 'requestId'>,
): Promise<void> {
  await expect(error).toBeVisible();
  await expect(error).toContainText(body.message);
  await expect(error.getByTestId('action-error-hint')).toContainText(body.hint);
  await expect(error.getByTestId('action-error-request-id')).toContainText(body.requestId);

  // A flash toast or a self-clearing banner would be gone by now.
  await page.clock.runFor(STAYS_VISIBLE_MS);
  await expect(error).toBeVisible();
  await expect(error).toContainText(body.message);
  await expect(error.getByTestId('action-error-hint')).toContainText(body.hint);
  await expect(error.getByTestId('action-error-request-id')).toContainText(body.requestId);
}

async function openPathPage(page: Page): Promise<void> {
  await skipSetupWizard(page);
  await page.route('**/api/v1/license', (route) => route.fulfill({ json: PRO_LICENCE }));
  await page.goto('/path');
  await expect(page.getByTestId('page-header-title')).toBeVisible({ timeout: 10000 });
}

test.describe('Sign-in lockout', () => {
  test.use({ storageState: { cookies: [], origins: [] } });

  test('says the address is paused, with the wait and the request id', async ({ page }) => {
    const body: ApiErrBody = {
      code: 'rate_limited',
      message: 'Sign-in from this address is paused after too many failed attempts.',
      hint: 'Wait 15 minutes, then sign in again with the correct username and password.',
      requestId: 'E2E-LOCK',
      retryAfter: 900,
    };
    await page.goto('/');
    await fail(page, '**/api/v1/auth/login', 'POST', 429, body, { 'Retry-After': '900' });

    await page.getByLabel(/username/i).fill(TEST_CREDENTIALS.username);
    await page.getByLabel(/password/i).fill(TEST_CREDENTIALS.password);
    await page.getByTestId('login-submit').click();

    const error = page.getByTestId('login-action-error');
    await expectInlineError(error, page, body);
    await expect(error).not.toContainText(/invalid credentials/i);
  });
});

test.describe('Settings save failure', () => {
  test('names the path and renders the command as code', async ({ page }) => {
    const body: ApiErrBody = {
      code: 'permission_denied',
      message: 'The service cannot access /etc/seed/seed.json: permission denied.',
      hint: 'Give the account the service runs as access to it; check with `ls -ld /etc/seed/seed.json`.',
      requestId: 'E2E-SETTINGS',
    };
    await skipSetupWizard(page);
    await page.goto('/');
    await fail(page, '**/api/v1/settings', 'PUT', 403, body);

    await sidebarSettingsButton(page).click();
    await expect(page.getByTestId('settings-drawer')).toBeVisible({ timeout: 5000 });
    await page.getByRole('tab', { name: 'Tests' }).click();
    await page.getByTestId('thresholds-settings-section').click();
    await page.locator('#dns-good').fill('123');

    const error = page.getByTestId('settings-action-error');
    await expectInlineError(error, page, {
      ...body,
      hint: 'Give the account the service runs as access to it; check with',
    });
    await expect(error.getByTestId('action-error-hint').locator('code')).toHaveText(
      'ls -ld /etc/seed/seed.json',
    );
  });
});

test.describe('Path test failure', () => {
  test('points at the destination that did not resolve', async ({ page }) => {
    const body: ApiErrBody = {
      code: 'invalid_input',
      field: 'destination',
      message: 'no-such-host.invalid does not resolve to an address.',
      hint: "Check the spelling, or enter the destination's IP address.",
      requestId: 'E2E-PATH',
    };
    await openPathPage(page);
    await fail(page, '**/api/v1/path/path', 'POST', 400, body);

    await page
      .getByLabel(/enter .*(target|destination|host)/i)
      .first()
      .fill('no-such-host.invalid');
    await page.getByRole('button', { name: /^trace$/i }).click();

    await expectInlineError(page.getByTestId('path-action-error'), page, body);
  });
});

test.describe('Device scan failure', () => {
  test('a refused start says what to grant', async ({ page }) => {
    const body: ApiErrBody = {
      code: 'permission_denied',
      message: 'The service does not have the privilege to open the network interface.',
      hint: 'Grant the binary raw-socket access: `sudo setcap cap_net_raw,cap_net_admin+eip /usr/bin/seed`, then retry.',
      requestId: 'E2E-SCAN',
    };
    await openPathPage(page);
    await fail(page, '**/api/v1/security/devices/scan', 'POST', 403, body);

    await page.getByTestId('discovery-scan-button').first().click();

    const error = page.getByTestId('scan-action-error');
    await expectInlineError(error, page, { ...body, hint: 'Grant the binary raw-socket access:' });
    await expect(error.getByTestId('action-error-hint').locator('code')).toHaveText(
      'sudo setcap cap_net_raw,cap_net_admin+eip /usr/bin/seed',
    );
  });

  test('a scan that stops on an error reports it from the status poll', async ({ page }) => {
    await openPathPage(page);
    await page.route('**/api/v1/security/devices/scan', (route) =>
      route.request().method() === 'POST'
        ? route.fulfill({ status: 202, json: { status: 'started' } })
        : route.fallback(),
    );
    let polls = 0;
    await page.route('**/api/v1/security/devices/status', async (route) => {
      const response = await route.fetch();
      const real = (await response.json()) as Record<string, unknown>;
      polls += 1;
      await route.fulfill({
        response,
        json: {
          ...real,
          scanning: false,
          lastError: 'The device scan stopped on an error before it finished.',
          lastErrorCode: 'internal',
          lastErrorHint: 'Start the scan again.',
        },
      });
    });

    await page.getByTestId('discovery-scan-button').first().click();

    const error = page.getByTestId('scan-action-error');
    await expect(error).toBeVisible({ timeout: 10000 });
    await expect(error).toContainText('The device scan stopped on an error before it finished.');
    await expect(error.getByTestId('action-error-hint')).toContainText('Start the scan again.');
    expect(polls).toBeGreaterThan(0);

    await page.clock.runFor(STAYS_VISIBLE_MS);
    await expect(error).toBeVisible();
    await expect(error).toContainText('The device scan stopped on an error before it finished.');
  });
});
