import { skipSetupWizard } from '@mustardseednetworks/ui-shared/e2e/auth';
import { expect, type Page } from '@playwright/test';
import { test } from './fixtures';
import { sidebarSettingsButton } from './helpers/auth';

/**
 * The in-place update (S-U1, ADR-0037): off, check or automatic.
 *
 * The mode round trip runs against the E2E daemon: choosing Check only saves
 * update.json, and the daemon's checker reads it at its next round, six hours
 * away, so the suite never reaches a release source. Global setup answered
 * the first-run update question off, and the test ends on off again.
 *
 * The notice, the release notes and Roll back need a newer release or an
 * earlier update, which the daemon never has offline, so those tests serve the
 * update state from a fixture.
 */

const AVAILABLE = {
  settings: { mode: 'check', source: '' },
  availability: {
    checkedAt: '2026-12-14T12:00:00Z',
    running: '0.300.0',
    latest: '0.301.0',
    available: true,
    notesUrl: 'https://github.com/MustardSeedNetworks/seed/releases/tag/v0.301.0',
  },
  lastAttempt: null,
  undone: null,
  requestPending: false,
  runActive: false,
  rollback: null,
  updater: null,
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

async function choose(page: Page, mode: 'off' | 'check' | 'automatic'): Promise<void> {
  const put = page.waitForResponse(
    (r) => r.request().method() === 'PUT' && r.url().endsWith('/api/v1/update/settings'),
  );
  // The radio follows the saved state, so it reads checked only once the PUT
  // has answered.
  await page.getByTestId(`update-mode-${mode}`).click();
  const response = await put;
  expect(response.status()).toBe(200);
  expect(response.request().postDataJSON()).toEqual({ mode });
  await expect(page.getByTestId(`update-mode-${mode}`)).toBeChecked();
}

test.describe('In-place update', () => {
  test.beforeEach(async ({ page }) => {
    await skipSetupWizard(page);
  });

  test('an admin chooses check, then automatic, then off again', async ({ page }) => {
    await openUpdates(page);
    await expect(page.getByTestId('update-mode-off')).toBeChecked();
    await expect(page.getByTestId('update-check-now')).toHaveCount(0);

    await choose(page, 'check');
    await expect(page.getByTestId('update-check-now')).toBeVisible();
    await choose(page, 'automatic');

    await openUpdates(page);
    await expect(page.getByTestId('update-mode-automatic')).toBeChecked();

    await choose(page, 'off');
    await openUpdates(page);
    await expect(page.getByTestId('update-mode-off')).toBeChecked();
    await expect(page.getByTestId('update-check-now')).toHaveCount(0);
  });

  test('an admin reads the notes as text and rolls back after confirming', async ({ page }) => {
    const body = '## Fixes\n<b>not bold</b>';
    let rollbacks = 0;
    const state = {
      ...AVAILABLE,
      rollback: { version: '0.299.0', replacedBy: '0.300.0', at: '2026-12-13T03:10:00Z' },
    };
    await page.route('**/api/v1/update', (route) => route.fulfill({ json: state }));
    await page.route('**/api/v1/update/changelog', (route) =>
      route.fulfill({
        json: {
          target: '0.301.0',
          releases: [{ tag: 'v0.301.0', body, publishedAt: '2026-12-14T00:00:00Z' }],
        },
      }),
    );
    await page.route('**/api/v1/update/rollback', (route) => {
      rollbacks += 1;
      return route.fulfill({ status: 202, json: { ...state, requestPending: true } });
    });
    await openUpdates(page);

    await expect(page.getByTestId('update-changelog-body')).toHaveText(body);
    await expect(page.getByTestId('update-changelog-body').locator('b')).toHaveCount(0);

    await page.getByTestId('update-rollback-open').click();
    const dialog = page.getByTestId('confirm-dialog');
    await expect(dialog).toContainText('Everything saved since then is discarded');
    expect(rollbacks).toBe(0);
    const rollbackRequest = page.waitForRequest('**/api/v1/update/rollback');
    await dialog.getByRole('button', { name: 'Roll back' }).click();
    // The button disables while the request is in flight, so wait for the
    // request itself rather than reading the count after the disable.
    expect((await rollbackRequest).postDataJSON()).toEqual({ version: '0.299.0' });
    await expect(page.getByTestId('update-rollback-open')).toBeDisabled();
    expect(rollbacks).toBe(1);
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

  for (const width of [390, 1280])
    test(`notices above the page keep apart at ${width} px`, async ({ page }) => {
      await page.setViewportSize({ width, height: 844 });
      await page.route('**/api/v1/update', (route) => route.fulfill({ json: AVAILABLE }));
      await page.route('**/api/v1/license', (route) =>
        route.fulfill({
          json: {
            tier: 'Free',
            tierValue: 0,
            isTrialMode: false,
            canMintTokens: false,
            activated: false,
            features: [],
            reason: 'misplaced',
            fix: { file: '/tmp/.license', command: 'seed license move', shell: 'posix' },
          },
        }),
      );
      await page.goto('/');
      await expect(page.getByTestId('license-notice')).toBeVisible();
      const update = page.getByTestId('update-notice');
      await expect(update).toBeVisible();

      const header = await page.getByTestId('page-header-title').boundingBox();
      const box = await update.boundingBox();
      expect((header?.y ?? 0) - (box ? box.y + box.height : 0)).toBeGreaterThanOrEqual(16);
      const below = await page.getByTestId('license-notice').evaluate((notice) => {
        const next = notice.nextElementSibling;
        return next ? next.getBoundingClientRect().top - notice.getBoundingClientRect().bottom : 0;
      });
      expect(below).toBe(16);
    });

  test('an install the updater would not take is refused, and works after', async ({ page }) => {
    let on = false;
    let state: Record<string, unknown> = AVAILABLE;
    await page.route('**/api/v1/update', (route) => route.fulfill({ json: state }));
    await page.route('**/api/v1/update/install', (route) => {
      if (on) {
        state = { ...AVAILABLE, requestPending: true };
        return route.fulfill({ status: 202, json: state });
      }
      const fix = 'sudo systemctl enable --now seed-update.path';
      state = {
        ...AVAILABLE,
        updater: { state: 'off', name: 'seed-update.path', fix, shell: 'posix' },
      };
      return route.fulfill({
        status: 409,
        json: { error: { code: 'conflict', message: 'The updater is switched off.' } },
      });
    });
    await page.goto('/');

    await page.getByTestId('update-install').click();
    const why = page.getByTestId('update-notice-updater');
    await expect(why).toContainText('switched off (seed-update.path)');
    await expect(why).toContainText('sudo systemctl enable --now seed-update.path');
    await expect(page.getByTestId('update-install-error')).toHaveCount(0);
    await expect(page.getByTestId('update-request-pending')).toHaveCount(0);

    on = true;
    await page.getByTestId('update-install').click();
    await expect(page.getByTestId('update-request-pending')).toBeVisible();
    await expect(why).toHaveCount(0);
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

  const UNDONE = { version: '0.301.0', at: '2026-12-14T03:10:00Z' };
  for (const { cause, over, says, next } of [
    {
      cause: 'start_limit',
      over: { held: true },
      says: 'Install it by hand',
      next: 'until a newer release is out',
    },
    {
      cause: 'start_silent',
      over: { held: true },
      says: 'stopped getting on',
      next: 'until a newer release is out',
    },
    { cause: 'cut_short', over: { held: false }, says: 'was cut off', next: 'tries 0.301.0 again' },
    {
      cause: 'failed',
      over: { held: true, until: '2026-12-21T03:10:00Z' },
      says: 'did not start as it should',
      next: '2026',
    },
  ]) {
    test(`an admin reads why an update was undone: ${cause}`, async ({ page }) => {
      const state = {
        ...AVAILABLE,
        settings: { mode: 'automatic', source: '' },
        undone: { ...UNDONE, cause, ...over },
      };
      await page.route('**/api/v1/update', (route) => route.fulfill({ json: state }));
      await page.route('**/api/v1/update/undone/log', (route) =>
        route.fulfill({ json: { lines: ['opening the database', '<b>out of memory</b>'] } }),
      );
      await openUpdates(page);

      await expect(page.getByTestId('undone-update-cause')).toContainText(says);
      await expect(page.getByTestId('undone-update-next')).toContainText(next);
      await expect(page.getByTestId('undone-update-log')).toContainText('<b>out of memory</b>');
      await expect(page.getByTestId('undone-update-log').locator('b')).toHaveCount(0);
    });
  }

  test('Install ends the hold on an undone release', async ({ page }) => {
    const held = {
      ...AVAILABLE,
      settings: { mode: 'automatic', source: '' },
      undone: { ...UNDONE, cause: 'start_limit', held: true },
    };
    let installed = false;
    await page.route('**/api/v1/update', (route) =>
      route.fulfill({ json: installed ? { ...held, requestPending: false, undone: null } : held }),
    );
    await page.route('**/api/v1/update/undone/log', (route) =>
      route.fulfill({ json: { lines: [] } }),
    );
    await page.route('**/api/v1/update/install', (route) => {
      installed = true;
      return route.fulfill({ status: 202, json: { ...held, requestPending: true } });
    });
    await openUpdates(page);
    await expect(page.getByTestId('undone-update-log')).toHaveCount(0);

    await page.getByTestId('undone-update-install').click();
    await expect(page.getByTestId('undone-update-install')).toBeDisabled();
    await openUpdates(page);
    await expect(page.getByTestId('update-mode-automatic')).toBeChecked();
    await expect(page.getByTestId('undone-update')).toHaveCount(0);
  });

  test('a viewer reads why, without the log or Install', async ({ page }) => {
    let logReads = 0;
    await page.route('**/api/v1/users/me', (route) =>
      route.fulfill({ json: { username: 'reader', role: 'viewer', isActive: true } }),
    );
    await page.route('**/api/v1/update', (route) =>
      route.fulfill({ json: { ...AVAILABLE, undone: { ...UNDONE, cause: 'failed', held: true } } }),
    );
    await page.route('**/api/v1/update/undone/log', (route) => {
      logReads += 1;
      return route.fulfill({ status: 403, json: {} });
    });
    await openUpdates(page);

    await expect(page.getByTestId('undone-update-next')).toContainText('by itself');
    await expect(page.getByTestId('undone-update-install')).toHaveCount(0);
    expect(logReads).toBe(0);
  });
});
