import { disableAnimations } from '@mustardseednetworks/ui-shared/e2e/auth';
import { expect, test } from '@playwright/test';
import { claimThroughWizard, servePendingSetup, skipSecondFactor } from './helpers/setup-wizard';

/**
 * First-run questions about outside connections, the EoX feed (UI-SEED-47,
 * seed#3460) and the vendor management APIs (seed#3519), against the E2E daemon.
 *
 * Global setup has already completed first run on the shared daemon, so this
 * stands in for a fresh install with route stubs: setup status says setup is
 * needed, setup completion succeeds, and each question reads as unanswered. The
 * sign-in that follows and the saved answers are the daemon's own.
 *
 * Each answer is saved as off, the default; lifecycle.spec.ts saves the same.
 */

test.use({ storageState: { cookies: [], origins: [] } });

test('setup ends by asking about outside connections, each off by default', async ({ page }) => {
  await disableAnimations(page);
  await servePendingSetup(page);
  await page.route(/\/api\/v1\/setup\/complete$/, (route) =>
    route.fulfill({ json: { status: 'success' } }),
  );
  await page.route(/\/api\/v1\/lifecycle\/feed$/, (route) =>
    route.request().method() === 'GET'
      ? route.fulfill({
          json: {
            choice: 'unanswered',
            endpoint: '',
            tokenUrl: '',
            clientId: '',
            hasClientSecret: false,
            fetched: 0,
          },
        })
      : route.continue(),
  );

  await page.route(/\/api\/v1\/integrations\/(meraki|paloalto)$/, (route) =>
    route.request().method() === 'GET'
      ? route.fulfill({
          json: { choice: 'unanswered', endpoint: '', hasApiKey: false, apiKeyNeedsReentry: false },
        })
      : route.continue(),
  );

  await page.goto('/');
  await claimThroughWizard(page, { code: 'fresh-install-token' });
  await skipSecondFactor(page);
  // The suite daemon approves every interface, so the host is ready.
  await page.getByTestId('setup-readiness-continue').click();
  await page.getByTestId('setup-snmp-skip').click();

  await expect(page.getByTestId('setup-eox-step')).toBeVisible();
  await expect(page.getByTestId('eox-feed-off')).toBeChecked();
  await expect(page.getByTestId('setup-eox-save')).toBeEnabled();

  const put = page.waitForResponse(
    (r) => r.request().method() === 'PUT' && r.url().endsWith('/api/v1/lifecycle/feed'),
  );
  await page.getByTestId('setup-eox-save').click();
  const response = await put;
  expect(response.status(), 'PUT /api/v1/lifecycle/feed').toBe(200);
  expect(((await response.json()) as { choice: string }).choice).toBe('off');

  await expect(page.getByTestId('setup-eox-step')).toBeHidden();
  for (const vendor of ['meraki', 'paloalto']) {
    await expect(page.getByTestId(`integration-${vendor}-off`)).toBeChecked();
  }
  await page.getByTestId('setup-integrations-save').click();
  await expect(page.getByTestId('setup-integrations-step')).toBeHidden();
  await expect(page.getByTestId('page-header-title')).toBeVisible({ timeout: 10000 });
});
