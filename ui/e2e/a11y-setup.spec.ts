import { axeViolations, tabTo } from '@mustardseednetworks/ui-shared/e2e/a11y';
import { disableAnimations } from '@mustardseednetworks/ui-shared/e2e/auth';
import { expect, test } from '@playwright/test';
import axe from 'axe-core';
import { TEST_CREDENTIALS } from './helpers/auth';
import { servePendingSetup } from './helpers/setup-wizard';

/**
 * First-run setup with no pointer, and axe on each step (FR-A11Y). Global setup
 * already claimed the shared daemon, so three routes stand in for a fresh
 * install; the sign-in and the later steps are the daemon's own.
 */
test.use({ storageState: { cookies: [], origins: [] } });

test('sets Seed up from the keyboard alone', async ({ page, browserName }) => {
  test.skip(browserName === 'webkit', 'Safari tabs to buttons only by setting');
  await disableAnimations(page);
  await page.addInitScript({ content: axe.source });
  await servePendingSetup(page);
  await page.route(/\/api\/v1\/setup\/complete$/, (route) =>
    route.fulfill({ json: { status: 'success' } }),
  );
  await page.route(/\/api\/v1\/lifecycle\/feed$/, (route) =>
    route.request().method() === 'GET'
      ? route.fulfill({
          json: {
            choice: 'unanswered',
            endpoint: '',
            tokenUrl: '',
            clientId: '',
            hasClientSecret: false,
            fetched: 0,
          },
        })
      : route.continue(),
  );
  const control = (id: string) => page.getByTestId(id);

  await page.goto('/');
  await tabTo(page, control('setup-token'));
  await page.keyboard.type('fresh-install-token');
  await expect(control('setup-username')).toHaveValue(TEST_CREDENTIALS.username);
  await tabTo(page, control('setup-password'));
  await page.keyboard.type(TEST_CREDENTIALS.password);
  expect(await axeViolations(page), 'account').toEqual([]);
  await tabTo(page, control('setup-account-continue'));
  await page.keyboard.press('Enter');

  // Arrow keys move the choice within a radio group.
  await tabTo(page, control('setup-updates-on'));
  await page.keyboard.press('ArrowDown');
  await expect(control('setup-updates-off')).toBeChecked();
  expect(await axeViolations(page), 'updates').toEqual([]);
  await tabTo(page, control('setup-submit'));
  await page.keyboard.press('Enter');

  // The rest of the steps, each left by the control that moves setup on.
  for (const next of [
    'setup-secure-skip',
    'setup-readiness-continue',
    'setup-snmp-skip',
    'setup-eox-save',
  ]) {
    await expect(control(next)).toBeEnabled();
    expect(await axeViolations(page), next).toEqual([]);
    await tabTo(page, control(next));
    await page.keyboard.press('Enter');
  }
  await expect(control('page-header-title')).toBeVisible();
});
