import { skipSetupWizard } from '@mustardseednetworks/ui-shared/e2e/auth';
import { type APIRequestContext, expect } from '@playwright/test';
import { test } from './fixtures';
import { loginAndAwaitDashboard, sidebarSettingsButton, TEST_CREDENTIALS } from './helpers/auth';

/**
 * Restart Seed (D-SEED-126): an administrator restarts Seed from Settings,
 * confirmed with the password (ADR 0036). Seed re-executes in place, the page
 * reloads once /__version reports a new startedAt. Sessions live in memory
 * (D-SEED-132), so the restart signs the administrator out and they sign in
 * again.
 * Serial: the restart briefly takes the shared daemon away from other specs.
 */

async function startedAt(request: APIRequestContext): Promise<string> {
  const body = (await (await request.get('/__version')).json()) as { startedAt: string };
  return body.startedAt;
}

test('an administrator restarts Seed and signs in again', async ({ page, request }) => {
  await skipSetupWizard(page);
  await page.goto('/');
  await expect(page.getByTestId('page-header-title')).toBeVisible({ timeout: 10000 });
  const before = await startedAt(request);

  await sidebarSettingsButton(page).click();
  await expect(page.getByTestId('settings-drawer')).toBeVisible({ timeout: 5000 });
  const section = page.getByTestId('restart-seed-section');
  await section.getByRole('button', { expanded: false }).first().click();
  await section.getByTestId('restart-seed-open').click();
  await expect(page.getByTestId('restart-seed-warning')).toBeVisible();
  await page.getByTestId('restart-seed-confirm').click();

  const stepUp = page.getByTestId('step-up-dialog');
  await expect(stepUp).toBeVisible();
  await stepUp.getByTestId('step-up-password').fill(TEST_CREDENTIALS.password);
  const reloaded = page.waitForEvent('load', { timeout: 60_000 });
  await stepUp.getByTestId('step-up-confirm').click();
  await reloaded;

  expect(await startedAt(request)).not.toBe(before);
  await expect(page.getByTestId('login-title')).toBeVisible({ timeout: 10000 });
  await loginAndAwaitDashboard(page);
  await expect(page.getByTestId('settings-drawer')).toBeHidden();
});
