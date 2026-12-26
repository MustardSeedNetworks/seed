import { AUTH_STORAGE_STATE } from '@mustardseednetworks/ui-shared/e2e/auth';
import { expect, type Page } from '@playwright/test';
import type { WiFiCaptureResponse } from '../src/types/generated/wifi-capture-response';
import { test } from './fixtures';
import { TEST_CREDENTIALS } from './helpers/auth';

/**
 * Starting and stopping the Wi-Fi capture (D-SEED-307). No runner has a Wi-Fi
 * card and the suite's daemon has no license, so the capture routes and the
 * license are answered here. The daemon's own routes have Go tests.
 */

test.use({ storageState: AUTH_STORAGE_STATE });

const OFF: WiFiCaptureResponse = {
  supported: true,
  state: 'off',
  restoreCommand: 'sudo seed interface restore-wifi',
  cards: [{ name: 'wlan-test0', network: 'Shop floor' }],
};

/** Answers the capture routes as a host whose card is wlan-test0. */
async function hostWithACard(page: Page, off = OFF): Promise<unknown[]> {
  const started: unknown[] = [];
  let now = off;
  await page.route('**/api/v1/license', (route) =>
    route.fulfill({
      json: { tier: 'Pro', tierValue: 2, activated: true, features: ['wifi_analysis'] },
    }),
  );
  await page.route('**/api/v1/wifi/capture', (route) => route.fulfill({ json: now }));
  await page.route('**/api/v1/wifi/capture/start', (route) => {
    if (!route.request().headers()['x-seed-step-up']) {
      return route.fulfill({
        status: 403,
        json: { code: 'permission_denied', message: 'Password needed', field: 'X-Seed-Step-Up' },
      });
    }
    started.push(route.request().postDataJSON());
    now = { ...off, state: 'on', card: 'wlan-test0' };
    return route.fulfill({ json: now });
  });
  await page.route('**/api/v1/wifi/capture/stop', (route) => {
    now = off;
    return route.fulfill({ json: now });
  });
  return started;
}

test('names what disconnects, asks for the password, starts and stops', async ({ page }) => {
  const started = await hostWithACard(page);
  await page.goto('/wifi');

  await page.getByTestId('wifi-capture-start').click();
  await expect(page.getByTestId('wifi-capture-consequence')).toContainText('Shop floor');
  expect(started).toEqual([]);
  await page.getByRole('dialog').getByRole('button', { name: 'Start capture' }).click();
  const stepUp = page.getByTestId('step-up-dialog');
  await stepUp.getByTestId('step-up-password').fill(TEST_CREDENTIALS.password);
  expect(started).toEqual([]);
  await stepUp.getByTestId('step-up-confirm').click();

  await expect(page.getByTestId('wifi-capture-state')).toContainText('wlan-test0');
  expect(started).toEqual([{ card: 'wlan-test0' }]);

  await page.getByTestId('wifi-capture-stop').click();
  await expect(page.getByTestId('wifi-capture-start')).toBeEnabled();
});

test('a card that carries the connection says why it cannot be used', async ({ page }) => {
  await hostWithACard(page, {
    ...OFF,
    cards: [{ name: 'wlan-test0', network: 'Shop floor', refusal: 'own_connection' }],
  });
  await page.goto('/wifi');

  await expect(page.getByTestId('wifi-capture-refusal')).toContainText('wlan-test0');
  await expect(page.getByTestId('wifi-capture-start')).toBeDisabled();
});
