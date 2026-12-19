import { skipSetupWizard } from '@mustardseednetworks/ui-shared/e2e/auth';
import { expect, type Page } from '@playwright/test';
import { test } from './fixtures';
import { sidebarSettingsButton } from './helpers/auth';

/**
 * The opt-in in-place update (S-U1, ADR-0037).
 *
 * The toggle round trip runs against the E2E daemon: turning checking on only
 * saves update.json, and the daemon's checker reads it at its next round, six
 * hours away, so the suite never reaches a release source. The test ends with
 * both settings off, as the shared daemon started.
 *
 * The notice needs a newer release, which the daemon never finds offline, so
 * those tests serve the update state from a fixture.
 */

const AVAILABLE = {
  settings: { check: true, automatic: false, source: '' },
  availability: {
    checkedAt: '2026-12-14T12:00:00Z',
    running: '0.300.0',
    latest: '0.301.0',
    available: true,
    notesUrl: 'https://github.com/MustardSeedNetworks/seed/releases/tag/v0.301.0',
  },
  lastAttempt: null,
  requestPending: false,
  runActive: false,
};

async function openUpdates(page: Page): Promise<void> {
  await page.goto('/');
  await expect(page.getByTestId('page-header-title')).toBeVisible({
    timeout: 10000,
  });
  await sidebarSettingsButton(page).click();
  await expect(page.getByTestId('settings-drawer')).toBeVisible({
    timeout: 5000,
  });
  await page.getByRole('tab', { name: 'About' }).click();
  await expect(page.getByTestId('update-section')).toBeVisible();
}

async function toggle(page: Page, testId: string): Promise<void> {
  const put = page.waitForResponse(
    (r) => r.request().method() === 'PUT' && r.url().endsWith('/api/v1/update/settings'),
  );
  await page.getByTestId(testId).click();
  expect((await put).status()).toBe(200);
}

test.describe('In-place update', () => {
  test.beforeEach(async ({ page }) => {
    await skipSetupWizard(page);
  });

  test('an admin turns checking and automatic install on, and both off', async ({ page }) => {
    await openUpdates(page);
    const check = page.getByTestId('update-check-toggle');
    const automatic = page.getByTestId('update-automatic-toggle');
    await expect(check).toHaveAttribute('aria-checked', 'false');
    await expect(automatic).toBeDisabled();

    await toggle(page, 'update-check-toggle');
    await expect(check).toHaveAttribute('aria-checked', 'true');
    await toggle(page, 'update-automatic-toggle');

    await openUpdates(page);
    await expect(check).toHaveAttribute('aria-checked', 'true');
    await expect(automatic).toHaveAttribute('aria-checked', 'true');

    // Checking off takes automatic install with it.
    await toggle(page, 'update-check-toggle');
    await openUpdates(page);
    await expect(check).toHaveAttribute('aria-checked', 'false');
    await expect(automatic).toHaveAttribute('aria-checked', 'false');
    await expect(automatic).toBeDisabled();
  });

  test('the notice offers an admin the notes and Install', async ({ page }) => {
    let installs = 0;
    await page.route('**/api/v1/update', (route) => route.fulfill({ json: AVAILABLE }));
    await page.route('**/api/v1/update/install', (route) => {
      installs += 1;
      return route.fulfill({
        status: 202,
        json: { ...AVAILABLE, requestPending: true },
      });
    });
    await page.goto('/');

    await expect(page.getByTestId('update-notice-version')).toContainText('0.301.0');
    await expect(page.getByTestId('update-notes-link')).toHaveAttribute(
      'href',
      AVAILABLE.availability.notesUrl,
    );
    await page.getByTestId('update-install').click();
    await expect(page.getByTestId('update-request-pending')).toBeVisible();
    await expect(page.getByTestId('update-install')).toBeDisabled();
    expect(installs).toBe(1);
  });

  test('the notice offers a viewer no Install', async ({ page }) => {
    await page.route('**/api/v1/users/me', (route) =>
      route.fulfill({
        json: { username: 'reader', role: 'viewer', isActive: true },
      }),
    );
    await page.route('**/api/v1/update', (route) => route.fulfill({ json: AVAILABLE }));
    await page.goto('/');

    await expect(page.getByTestId('update-notice-version')).toContainText('0.301.0');
    await expect(page.getByTestId('update-notes-link')).toBeVisible();
    await expect(page.getByTestId('update-install')).toHaveCount(0);
  });
});
