import { AUTH_STORAGE_STATE } from '@mustardseednetworks/ui-shared/e2e/auth';
import { expect } from '@playwright/test';
import { test } from './fixtures';
import { sidebarSettingsButton } from './helpers/auth';

/**
 * An administrator finds a change in the audit log (D-SEED-166). Nothing is
 * mocked: a device is classed on the real daemon, which records who did it.
 */

test.use({ storageState: AUTH_STORAGE_STATE });

for (const width of [1440, 390]) {
  test(`an administrator reads who changed what at ${width} px`, async ({ page }, testInfo) => {
    // One address per project, width and repeat, so parallel runs share no row.
    const host = [...`audit-${testInfo.project.name}-${width}-${testInfo.repeatEachIndex}`].reduce(
      (n, c) => (n * 31 + c.charCodeAt(0)) % 65_536,
      7,
    );
    const hex = host.toString(16).toUpperCase().padStart(4, '0');
    const mac = `02:00:00:5F:${hex.slice(0, 2)}:${hex.slice(2)}`;

    await page.goto('/');
    await expect(page.getByTestId('page-header-title')).toBeVisible();
    const status = await page.evaluate(async (address) => {
      const { token } = await (await fetch('/api/v1/auth/csrf')).json();
      const put = (deviceClass: string) =>
        fetch(`/api/v1/security/devices/${address}/authorization`, {
          method: 'PUT',
          headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': token },
          body: JSON.stringify({ class: deviceClass }),
        });
      // Set and unset, so the shared daemon keeps no class.
      return [(await put('flagged')).status, (await put('unknown')).status];
    }, mac);
    expect(status).toEqual([200, 200]);

    // The rail's Settings button is behind the menu on a phone.
    await sidebarSettingsButton(page).click();
    await page.setViewportSize({ width, height: 900 });
    await page.getByRole('tab', { name: 'Account' }).click();
    await page.getByRole('button', { name: 'Audit log' }).click();
    // Other specs write to the same log, so look for this device's entry.
    const entry = page
      .getByTestId('audit-log-entry')
      .filter({ hasText: `device / ${mac}` })
      .last();
    const summary = entry.getByText('device.authorization.updated');
    await expect(summary).toBeVisible();
    await expect(entry.getByText(/^admin · /)).toBeVisible();
    await summary.click();
    await expect(entry.getByText('"class": "flagged"')).toBeVisible();

    const drawer = page.getByTestId('settings-drawer');
    expect(
      await drawer.evaluate((d) =>
        [d, ...d.querySelectorAll('*')].some(
          (e) => e.scrollWidth > e.clientWidth + 1 && getComputedStyle(e).overflowX === 'auto',
        ),
      ),
      'part of the entry is off to the side',
    ).toBe(false);
  });
}
