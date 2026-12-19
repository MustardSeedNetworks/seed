import { readFile } from 'node:fs/promises';
import { skipSetupWizard } from '@mustardseednetworks/ui-shared/e2e/auth';
import { expect, request as playwrightRequest } from '@playwright/test';
import { test } from './fixtures';
import { sidebarSettingsButton } from './helpers/auth';

/**
 * Trust this certificate (D-SEED-125, owner §29): the browser's own computer
 * installs Seed's certificate from a download, with no sudo on the Seed host,
 * so it works from a remote browser and before anyone signs in.
 */

test.describe('Trust this certificate', () => {
  test('Settings downloads a macOS profile and a .crt', async ({ page }) => {
    await skipSetupWizard(page);
    await page.goto('/');
    await expect(page.getByTestId('page-header-title')).toBeVisible({ timeout: 10000 });
    await sidebarSettingsButton(page).click();
    await expect(page.getByTestId('settings-drawer')).toBeVisible({ timeout: 5000 });
    const section = page.getByTestId('trust-certificate-section');
    await section.getByRole('button', { expanded: false }).first().click();
    const trust = section.getByTestId('trust-certificate');
    await expect(trust).toContainText('System Settings > Privacy & Security > Profiles');
    await expect(trust).toContainText('Trusted Root Certification Authorities');

    const profile = page.waitForEvent('download');
    await trust.getByTestId('trust-certificate-macos').click();
    const profileFile = await profile;
    expect(profileFile.suggestedFilename()).toBe('seed.mobileconfig');
    expect(await readFile(await profileFile.path(), 'utf8')).toContain('com.apple.security.root');

    const crt = page.waitForEvent('download');
    await trust.getByTestId('trust-certificate-crt').click();
    const crtFile = await crt;
    expect(crtFile.suggestedFilename()).toBe('seed.crt');
    expect(await readFile(await crtFile.path(), 'utf8')).toContain('-----BEGIN CERTIFICATE-----');
    await expect(trust.getByTestId('trust-certificate-error')).toHaveCount(0);
  });

  test.describe('signed out', () => {
    test.use({ storageState: { cookies: [], origins: [] } });

    test('the sign-in page offers the download', async ({ page }) => {
      await page.goto('/');
      await expect(page.getByTestId('login-title')).toBeVisible();
      const details = page.getByTestId('sign-in-trust-certificate');
      await details.locator('summary').click();
      const crt = page.waitForEvent('download');
      await details.getByTestId('trust-certificate-crt').click();
      expect((await crt).suggestedFilename()).toBe('seed.crt');
    });

    test('the certificate downloads with no session', async ({ baseURL }) => {
      const anonymous = await playwrightRequest.newContext({ ignoreHTTPSErrors: true });
      try {
        const response = await anonymous.get(`${baseURL}/api/v1/certificate?format=crt`);
        expect(response.status()).toBe(200);
        expect(response.headers()['content-disposition']).toContain('seed.crt');
        expect(await response.text()).toContain('-----BEGIN CERTIFICATE-----');
      } finally {
        await anonymous.dispose();
      }
    });
  });
});
