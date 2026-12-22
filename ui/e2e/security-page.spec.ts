import { skipSetupWizard } from '@mustardseednetworks/ui-shared/e2e/auth';
import { expect } from '@playwright/test';
import { test } from './fixtures';
import { mockBluetoothScanJob } from './helpers/bluetooth';

/**
 * Security Page (/security) E2E
 *
 * Covers the shell module's security posture surface:
 * - Page renders with the proper heading
 * - Account card and Guest Network Audit card slots are present
 * - Bluetooth card scans (via the jobs spine) and surfaces decoded devices
 */

test.describe('Security Page', () => {
  test.beforeEach(async ({ page }) => {
    await skipSetupWizard(page);
    await page.goto('/security');
    await expect(page.getByTestId('page-header-title')).toBeVisible({
      timeout: 10000,
    });
  });

  test('should render the page header with Security title', async ({ page }) => {
    await expect(page.getByTestId('page-header-title')).toBeVisible();
    await expect(page.getByTestId('page-header-description')).toBeVisible();
  });

  test('should land on the /security route', async ({ page }) => {
    await expect(page).toHaveURL(/\/security$/);
  });

  // #2641: the enrolment buttons once ran together as one word.
  test('should render the account card with separate controls', async ({ page }) => {
    // Not the passkey button: WebKit on Linux has no passkeys, so it is absent.
    const password = page.getByTestId('account-password-change');
    const totp = page.getByTestId('mfa-setup-totp');
    await expect(totp).toBeVisible();
    await expect(password).toBeVisible();

    const passwordBox = await password.boundingBox();
    const totpBox = await totp.boundingBox();
    if (!totpBox || !passwordBox) {
      throw new Error('The enrolment buttons are not laid out');
    }
    expect(totpBox.y - (passwordBox.y + passwordBox.height)).toBeGreaterThanOrEqual(8);
    expect(totpBox.height).toBeGreaterThanOrEqual(28);
  });

  test('should render the Guest Network Audit card', async ({ page }) => {
    await expect(page.locator('text=/guest.*network|guest.*audit/i').first()).toBeVisible({
      timeout: 5000,
    });
  });

  test('should render the Bluetooth card with a scan button', async ({ page }) => {
    await expect(page.getByTestId('bluetooth-scan-button')).toBeVisible({ timeout: 5000 });
    // The device list and its View all button appear once a scan finds devices.
    await expect(page.getByTestId('bluetooth-view-all')).toHaveCount(0);
  });

  test('should scan and show decoded devices in the full-screen modal', async ({ page }) => {
    await mockBluetoothScanJob(page);

    await page.getByTestId('bluetooth-scan-button').click();

    // Card summarizes the found devices once the job result lands.
    await expect(page.getByTestId('bluetooth-device-count')).toContainText('2', {
      timeout: 5000,
    });

    // The card lists them itself (D-SEED-142), strongest first.
    await expect(page.getByTestId('bluetooth-top-devices')).toContainText('AirPods Pro');

    // Open the full-screen device table and confirm the decoded fields render.
    await page.getByTestId('bluetooth-view-all').click();
    const modal = page.getByTestId('bluetooth-modal');
    await expect(modal).toBeVisible();
    await expect(modal).toContainText('AirPods Pro');
    await expect(modal).toContainText('Apple'); // decoded companyName column
    await expect(modal).toContainText('Fitbit Charge');
  });
});
