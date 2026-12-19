import { disableAnimations } from '@mustardseednetworks/ui-shared/e2e/auth';
import { expect, test } from '@playwright/test';
import { TEST_CREDENTIALS } from './helpers/auth';

/**
 * First-run interface approval (D-SEED-128), against the E2E daemon.
 *
 * Global setup has already completed first run on the shared daemon, and the
 * suite daemon approves every host interface (scripts/e2e-approve-interfaces.sh).
 * So this stands in for a fresh install with routes: setup status says setup
 * is needed, setup completion succeeds, and the interface list reports the
 * current interface unapproved until the approval has been answered. The
 * sign-in, the step-up and the approval are the daemon's own; the approval
 * answers "present", since the file already holds the interface.
 */

test.use({ storageState: { cookies: [], origins: [] } });

test('setup asks the new administrator to approve the interface Seed uses', async ({ page }) => {
  await disableAnimations(page);
  let approved = false;
  await page.route(/\/api\/v1\/setup\/status$/, (route) =>
    route.fulfill({
      json: {
        needsSetup: true,
        defaultUsername: TEST_CREDENTIALS.username,
        setupCodeStep: { file: '/tmp/t', command: 'sudo cat /tmp/t', shell: 'posix' },
      },
    }),
  );
  await page.route(/\/api\/v1\/setup\/complete$/, (route) =>
    route.fulfill({ json: { success: true } }),
  );
  await page.route(/\/api\/v1\/interfaces$/, async (route) => {
    const response = await route.fetch();
    const list = (await response.json()) as {
      currentInterface: string;
      ethernet: { name: string; approved: boolean }[];
    };
    await route.fulfill({
      response,
      json: {
        ...list,
        ethernet: list.ethernet.map((iface) =>
          iface.name === list.currentInterface ? { ...iface, approved } : iface,
        ),
      },
    });
  });

  await page.goto('/');
  await page.getByTestId('setup-token').fill('fresh-install-token');
  await page.getByLabel(/^Password\*?$/).fill(TEST_CREDENTIALS.password);
  await page.getByLabel(/^Confirm Password\*?$/).fill(TEST_CREDENTIALS.password);
  await page.getByRole('button', { name: 'Complete Setup' }).click();

  await expect(page.getByTestId('setup-interface-step')).toBeVisible();
  const posted = page.waitForResponse(
    (r) =>
      r.request().method() === 'POST' &&
      r.url().endsWith('/api/v1/interfaces/approvals') &&
      r.request().headers()['x-seed-step-up'] !== undefined,
  );
  await page.getByTestId('setup-interface-approve').click();

  const dialog = page.getByTestId('step-up-dialog');
  await expect(dialog).toBeVisible();
  await dialog.getByTestId('step-up-password').fill(TEST_CREDENTIALS.password);
  await dialog.getByTestId('step-up-confirm').click();

  const response = await posted;
  expect(response.status(), 'POST /api/v1/interfaces/approvals').toBe(200);
  approved = true;
  expect(((await response.json()) as { outcome: string }).outcome).toBe('present');
  await expect(page.getByTestId('setup-interface-step')).toBeHidden();
});
