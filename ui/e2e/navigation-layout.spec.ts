/**
 * navigation-layout.spec.ts — the rail, the Settings tabs and the moved cards
 * as the owner approved them on 2026-11-30.
 *
 * The unit tests (`navGroups.test.ts`, `SettingsDrawer.rolegate.test.tsx`) pin
 * the data. This asserts what an operator sees and clicks: the rail headings
 * and items in order, the Devices page's Groups tab and its link, the Settings
 * tabs, and discovery and packet capture on Discover & Trace rather than
 * Connectivity.
 */

import { AUTH_STORAGE_STATE, disableAnimations } from '@mustardseednetworks/ui-shared/e2e/auth';
import { expect } from '@playwright/test';
import { test } from './fixtures';
import { sidebarSettingsButton } from './helpers/auth';

test.use({
  storageState: AUTH_STORAGE_STATE,
  viewport: { width: 1440, height: 900 },
});

test.beforeEach(async ({ page }) => {
  await disableAnimations(page);
});

test('the rail lists the approved groups and routes in order', async ({ page }) => {
  await page.goto('/dashboard', { waitUntil: 'domcontentloaded' });
  await expect(page.getByTestId('page-header-title')).toBeVisible({
    timeout: 20000,
  });

  // Results & reports holds one item, so it has no heading of its own.
  await expect(page.getByTestId('sidebar-group-heading').filter({ visible: true })).toHaveText([
    'Overview',
    'This device',
    'Tests',
    'Devices',
    'Network monitoring',
    'System',
  ]);
  await expect(page.getByTestId(/^sidebar-nav-/).filter({ visible: true })).toHaveText([
    'Dashboard',
    'Alerts',
    'Link',
    'Connectivity',
    'Wi-Fi',
    'AutoTest',
    'Discover & Trace',
    'Performance',
    'Security',
    'Devices',
    'Device configs',
    'Windows inventory',
    'Hardware lifecycle',
    'Topology',
    'Interfaces',
    'Flows',
    'IP SLA',
    'IP address usage',
    'Reports',
    'Logs',
  ]);
});

test('Devices keeps groups in a tab the URL remembers', async ({ page }) => {
  await page.goto('/dashboard', { waitUntil: 'domcontentloaded' });
  await expect(page.getByTestId('page-header-title')).toBeVisible({
    timeout: 20000,
  });
  await page.getByTestId('sidebar-nav-polling-targets').filter({ visible: true }).click();

  await expect(page.getByTestId('page-header-title')).toHaveText('Devices');
  await expect(page.getByTestId('page-header-eyebrow')).toHaveText('Devices');
  const tabs = page.getByTestId('devices-tabs');
  await expect(tabs.getByRole('tab')).toHaveText(['Devices', 'Groups']);
  await expect(tabs.getByRole('tab', { name: 'Devices' })).toHaveAttribute('aria-selected', 'true');
  await expect(page.getByTestId('target-add')).toBeVisible();

  await tabs.getByRole('tab', { name: 'Groups' }).click();
  await expect(page).toHaveURL(/\/polling-targets\?tab=groups$/);
  await expect(page.getByTestId('group-add')).toBeVisible();
  // The rail keeps Devices current on the Groups tab.
  await expect(
    page.getByTestId('sidebar-nav-polling-targets').filter({ visible: true }),
  ).toHaveAttribute('aria-current', 'page');

  await page.reload();
  await expect(page.getByTestId('group-add')).toBeVisible({ timeout: 20000 });

  await page.getByTestId('devices-tabs').getByRole('tab', { name: 'Devices' }).click();
  await expect(page).toHaveURL(/\/polling-targets$/);
  await expect(page.getByTestId('target-add')).toBeVisible();
});

test('discovery and packet capture live on Discover & Trace, not Connectivity', async ({
  page,
}) => {
  await page.goto('/network', { waitUntil: 'domcontentloaded' });
  await expect(page.getByTestId('page-header-title')).toHaveText('Connectivity', {
    timeout: 20000,
  });
  await expect(page.getByTestId('page-header-eyebrow')).toHaveText('This device');
  // The page's own cards render before anything is asserted absent.
  await expect(page.getByTestId('network-card-details')).toBeVisible();
  await expect(page.getByTestId('discovery-scan-button')).toHaveCount(0);
  await expect(page.getByTestId('packet-capture')).toHaveCount(0);

  await page.getByTestId('sidebar-nav-path').filter({ visible: true }).click();
  await expect(page.getByTestId('page-header-title')).toHaveText('Discover & Trace');
  await expect(page.getByTestId('page-header-eyebrow')).toHaveText('Tests');
  await expect(page.getByTestId('discovery-scan-button').first()).toBeVisible();
  await expect(page.getByTestId('packet-capture')).toBeVisible();
});

test('Settings lists its tabs in the approved order', async ({ page }) => {
  await page.goto('/dashboard', { waitUntil: 'domcontentloaded' });
  await expect(page.getByTestId('page-header-title')).toBeVisible({
    timeout: 20000,
  });
  await sidebarSettingsButton(page).click();

  const drawer = page.getByTestId('settings-drawer');
  await expect(drawer.getByRole('tab')).toHaveText([
    'General',
    'Network & Discovery',
    'Tests',
    'Alert delivery',
    'Account',
    'About',
  ]);

  // Profiles is a section of General; Discovery sits with Network.
  await expect(drawer.getByTestId('profiles-settings-section')).toBeVisible();
  await drawer.getByRole('tab', { name: 'Network & Discovery' }).click();
  await expect(drawer.getByTestId('discovery-settings-section')).toBeVisible();
  await drawer.getByRole('tab', { name: 'Alert delivery' }).click();
  await expect(drawer.getByTestId('alert-email-section')).toBeVisible();
});
