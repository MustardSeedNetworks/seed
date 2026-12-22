import { AUTH_STORAGE_STATE } from '@mustardseednetworks/ui-shared/e2e/auth';
import { expect } from '@playwright/test';
import { test } from './fixtures';

/**
 * An operator classes a discovered device (S6-3d). The device list is mocked,
 * since a test host discovers an unpredictable handful; the class is written to
 * and read back from the real daemon, which takes one for any hardware address.
 */

test.use({ storageState: AUTH_STORAGE_STATE });

for (const width of [1440, 390]) {
  test(`an operator classes a device at ${width} px and the class persists`, async ({
    page,
  }, testInfo) => {
    // One address per project, width and repeat, so parallel runs share no state.
    const host = [...`${testInfo.project.name}-${width}-${testInfo.repeatEachIndex}`].reduce(
      (n, c) => (n * 31 + c.charCodeAt(0)) % 65_536,
      7,
    );
    const hex = host.toString(16).toUpperCase().padStart(4, '0');
    const mac = `02:00:00:5E:${hex.slice(0, 2)}:${hex.slice(2)}`;
    await page.setViewportSize({ width, height: 900 });
    await page.route('**/api/v1/security/devices', (route) =>
      route.fulfill({
        json: {
          devices: [
            {
              ip: '10.44.10.7',
              mac,
              hostname: 'printer-3',
              discoveryMethod: ['arp'],
              lastSeen: new Date().toISOString(),
              isLocal: true,
            },
          ],
        },
      }),
    );
    const open = async () => {
      await page.goto('/path');
      await page.getByTestId('discovery-card-maximize').click();
      await page.getByTestId('discovery-row-toggle').click();
      const select = page.getByTestId('device-authorization-select');
      await expect(select).toBeEnabled();
      return select;
    };

    let select = await open();
    await select.selectOption('unauthorized');
    await expect(page.getByTestId('device-class')).toHaveText('Unauthorized');

    select = await open();
    await expect(select).toHaveValue('unauthorized');
    await select.selectOption('unknown');
    await expect(page.getByTestId('device-class')).toBeHidden();
    await expect(select).toHaveValue('unknown');
  });
}
