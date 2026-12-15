import { expect, type Page, test } from '@playwright/test';
import { sidebarSettingsButton, skipSetupWizard, TEST_CREDENTIALS } from './helpers/auth';

/**
 * Step-up for host actions (D-SEED-124): changing this computer's network
 * settings asks for the signed-in user's password again. The real server
 * refuses the first request and grants the step-up; only the retried MTU
 * request, the one carrying the token, is answered here, so the run never
 * changes the test host's MTU.
 */

async function openMtuControl(page: Page): Promise<void> {
  await skipSetupWizard(page);
  await page.goto('/');
  await expect(page.getByTestId('page-header-title')).toBeVisible({ timeout: 10000 });
  await sidebarSettingsButton(page).click();
  await expect(page.getByTestId('settings-drawer')).toBeVisible({ timeout: 5000 });
  await page
    .getByRole('tab', { name: /network/i })
    .first()
    .click();
  const section = page.getByTestId('network-settings-section');
  await section.getByRole('button', { expanded: false }).first().click();
  await section.getByTestId('mtu-input').fill('1400');
}

test.describe('Step-up for host actions', () => {
  test('asks for the password, then applies the change with the token', async ({ page }) => {
    let tokenSent: string | null = null;
    await page.route('**/api/v1/network/mtu', async (route) => {
      tokenSent = route.request().headers()['x-seed-step-up'] ?? null;
      if (tokenSent === null) {
        await route.continue();
        return;
      }
      await route.fulfill({ status: 200, json: { success: true, mtu: 1400 } });
    });
    await openMtuControl(page);

    await page.getByTestId('mtu-apply').click();
    const dialog = page.getByTestId('step-up-dialog');
    await expect(dialog).toBeVisible();
    await dialog.getByTestId('step-up-password').fill(TEST_CREDENTIALS.password);
    await dialog.getByTestId('step-up-confirm').click();

    await expect(dialog).toBeHidden();
    expect(tokenSent).not.toBeNull();
    await expect(page.getByTestId('mtu-action-error')).toHaveCount(0);
  });

  test('a wrong password stays on the field; cancel changes nothing', async ({ page }) => {
    let tokensSent = 0;
    await page.route('**/api/v1/network/mtu', async (route) => {
      if (route.request().headers()['x-seed-step-up']) {
        tokensSent += 1;
      }
      await route.continue();
    });
    await openMtuControl(page);

    await page.getByTestId('mtu-apply').click();
    const dialog = page.getByTestId('step-up-dialog');
    await dialog.getByTestId('step-up-password').fill('not-the-password');
    await dialog.getByTestId('step-up-confirm').click();
    await expect(dialog.getByTestId('step-up-password')).toHaveAttribute('aria-invalid', 'true');

    await dialog.getByTestId('step-up-cancel').click();
    await expect(dialog).toBeHidden();
    await expect(page.getByTestId('mtu-action-error')).toBeVisible();
    expect(tokensSent).toBe(0);
  });
});
