import { skipSetupWizard } from '@mustardseednetworks/ui-shared/e2e/auth';
import { expect, type Page } from '@playwright/test';
import { test } from './fixtures';
import { openAccountSettings } from './helpers/auth';

/**
 * Licence feature gate (/path, /reports, /device-configs, /windows-inventory) E2E — seed#2688, seed#2669.
 *
 * Every licence-gated surface reads `features` off GET /api/v1/license
 * and nothing else. The endpoint never sent that field, so Pro and Trial
 * users were shown the Free upgrade gate on Path Analysis and Reports.
 *
 * The suite's daemon runs unlicensed and its activation state is the real
 * user config directory (Server.licenseDir has no CLI override), so a trial
 * cannot be started here without writing to the developer's own licence.
 * The paid tiers are driven by intercepting the endpoint with the exact
 * payload the Go handler now produces — internal/api's
 * TestLicenseStatusCarriesFeatures is what pins the server to that shape.
 *
 * Both gated routes are whole-page <GatedPreview> surfaces (#2669): on a tier
 * without the feature they render the pitch over a non-interactive sample, and
 * on a tier with it neither exists.
 */

const PRO_FEATURES = [
  'export_csv_json',
  'dns_monitoring',
  'ssl_cert_monitoring',
  'path_analysis',
  'wifi_analysis',
  'wifi_association_forensics',
  'rest_api',
];

async function stubLicence(page: Page, body: Record<string, unknown>): Promise<void> {
  await page.route('**/api/v1/license', async (route) => {
    await route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify(body),
    });
  });
}

const trialPayload = {
  tier: 'Trial',
  tierValue: 2,
  isTrialMode: true,
  trialDaysLeft: 14,
  canMintTokens: true,
  activated: true,
  features: PRO_FEATURES,
};

const proPayload = {
  tier: 'Pro',
  tierValue: 2,
  isTrialMode: false,
  canMintTokens: true,
  activated: true,
  features: PRO_FEATURES,
};

test.describe('licence feature gate', () => {
  test.beforeEach(async ({ page }) => {
    await skipSetupWizard(page);
  });

  for (const [label, payload] of [
    ['a trial', trialPayload],
    ['Pro', proPayload],
  ] as const) {
    test(`renders Path Analysis content on ${label}`, async ({ page }) => {
      await stubLicence(page, payload);
      await page.goto('/path');
      await expect(page.getByTestId('page-header-title')).toBeVisible({ timeout: 10000 });

      const main = page.getByRole('main');
      await expect(main.getByTestId('card').first()).toBeVisible({ timeout: 10000 });
      await expect(main.getByTestId('gated-preview')).toHaveCount(0);
    });

    test(`renders Reports content on ${label}`, async ({ page }) => {
      await stubLicence(page, payload);
      await page.goto('/reports');
      await expect(page.getByTestId('page-header-title')).toBeVisible({ timeout: 10000 });

      const main = page.getByRole('main');
      await expect(main.getByTestId('card').first()).toBeVisible({ timeout: 10000 });
      await expect(main.getByTestId('gated-preview')).toHaveCount(0);
    });
  }

  // Every route the UI gates as a whole page, with what the sample must show.
  // A page that renders the pitch over an empty body is the defect #2669 fixed.
  const GATED_ROUTES = [
    { path: '/path', pitch: 'Pro feature: Path Analysis', sample: '203.0.113.24' },
    { path: '/reports', pitch: 'Starter feature: Reports', sample: 'Executive summary' },
    {
      path: '/device-configs',
      pitch: 'Pro feature: Configuration backup',
      sample: 'switchport access vlan 30',
    },
    {
      path: '/windows-inventory',
      pitch: 'Pro feature: Windows inventory',
      sample: 'PowerEdge R660',
    },
  ] as const;

  for (const { path, pitch, sample } of GATED_ROUTES) {
    test(`previews the feature and pitches it on Free at ${path}`, async ({ page }) => {
      // No stub: the suite's own unlicensed daemon answers with `features: []`.
      await page.goto(path);
      await expect(page.getByTestId('page-header-title')).toBeVisible({ timeout: 10000 });

      const main = page.getByRole('main');
      await expect(main.getByTestId('gated-pitch')).toContainText(pitch, { timeout: 5000 });
      // The sample is the feature's own rendering, not an empty body.
      await expect(main.getByTestId('gated-preview')).toContainText(sample);
      await expect(main.getByTestId('gated-pitch')).toContainText('Settings > Account > License');
    });

    test(`leaves the sample unfocusable at ${path}`, async ({ page }) => {
      await page.goto(path);
      await expect(page.getByTestId('gated-preview')).toBeVisible({ timeout: 10000 });

      // tabIndex is a property `inert` does not change, so reading it proves
      // nothing: ask the engine instead — an inert control cannot take focus.
      const focusable = await page
        .getByTestId('gated-preview')
        .locator('[inert] button, [inert] a, [inert] input, [inert] select')
        .evaluateAll(
          (nodes) =>
            nodes.filter((node) => {
              (node as HTMLElement).focus();
              return document.activeElement === node;
            }).length,
        );
      expect(focusable).toBe(0);
    });
  }
});

test.describe('the end of a license', () => {
  // West of UTC: the page names the moment in the browser's zone.
  test.use({ timezoneId: 'America/Denver' });

  test.beforeEach(async ({ page }) => {
    await skipSetupWizard(page);
  });

  const inDays = (days: number): string =>
    new Date(Date.now() + days * 24 * 60 * 60 * 1000).toISOString();

  for (const [daysLeft, role] of [
    [30, 'status'],
    [7, 'alert'],
  ] as const) {
    test(`warns on every page ${daysLeft} days before`, async ({ page }) => {
      await stubLicence(page, { ...proPayload, expiresAt: inDays(daysLeft), daysLeft });
      for (const path of ['/', '/reports']) {
        await page.goto(path);
        const notice = page.getByTestId('license-notice');
        await expect(notice).toBeVisible({ timeout: 10000 });
        await expect(notice).toHaveAttribute('role', role);
        await expect(notice).toContainText(`in ${daysLeft} days`);
        await expect(notice).toContainText('To renew, contact Mustard Seed Networks');
      }
    });
  }

  test('the early warning can be closed for the session', async ({ page }) => {
    await stubLicence(page, { ...proPayload, expiresAt: inDays(20), daysLeft: 20 });
    await page.goto('/');
    const notice = page.getByTestId('license-notice');
    await expect(notice).toContainText('in 20 days', { timeout: 10000 });
    await notice.getByRole('button', { name: 'Close until you open Seed again' }).click();
    await expect(notice).toHaveCount(0);

    const read = page.waitForResponse('**/api/v1/license');
    await page.goto('/reports');
    await read;
    await expect(page.getByTestId('page-header-title')).toBeVisible({ timeout: 10000 });
    await expect(notice).toHaveCount(0);
  });

  const expired = {
    tier: 'Free',
    tierValue: 0,
    isTrialMode: false,
    canMintTokens: false,
    activated: false,
    features: [],
    reason: 'expired',
    expiredTier: 'Pro',
    previousTier: 'Pro',
    expiresAt: '2026-01-21T02:00:00Z',
  };

  test('an expired license is renewed, not replaced by a trial', async ({ page }) => {
    await stubLicence(page, expired);
    await page.goto('/reports');
    const notice = page.getByTestId('license-notice');
    await expect(notice).toContainText(/Your license expired on Jan 20, 2026, 7:00\sPM,/, {
      timeout: 10000,
    });
    await expect(notice).toContainText('The features of the Free edition still work.');
    const pitch = page.getByTestId('gated-pitch');
    await expect(pitch).toContainText('To renew, contact Mustard Seed Networks');
    await expect(pitch).not.toContainText('trial');

    await openAccountSettings(page);
    const section = page.getByTestId('license-settings-section');
    await expect(section.getByTestId('license-renew')).toBeVisible();
    await expect(section.getByTestId('license-key')).toBeVisible();
    await expect(section.getByTestId('license-trial')).toHaveCount(0);
  });

  test('a saved renewal asks for the restart on every page', async ({ page }) => {
    await stubLicence(page, { ...expired, restartFor: 'Pro' });
    await page.goto('/reports');
    const notice = page.getByTestId('license-notice');
    await expect(notice).toContainText('Saved: Pro. Restart Seed to use it.', { timeout: 10000 });
    await expect(notice).not.toContainText('To renew');
    await expect(page.getByTestId('gated-pitch')).toContainText('Saved: Pro. Restart Seed');
  });
});
