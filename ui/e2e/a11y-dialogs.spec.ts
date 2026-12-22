/**
 * a11y-dialogs.spec.ts — the dialogs an operator opens from a card (#388).
 *
 * `a11y-routes.spec.ts` walks the pages and the shell's three overlays; the
 * dialogs below open only from a click on a card or a menu, and the Bluetooth
 * table only once a scan has found something, so nothing reached them in the
 * assembled app. Each gets axe, a Tab trap check, and the check axe cannot
 * make: Escape closes it and hands focus back to a control outside it, not to
 * the top of the page.
 */

import { axeViolations } from '@mustardseednetworks/ui-shared/e2e/a11y';
import { AUTH_STORAGE_STATE, disableAnimations } from '@mustardseednetworks/ui-shared/e2e/auth';
import { expect, type Locator, type Page } from '@playwright/test';
import axe from 'axe-core';
import { test } from './fixtures';
import { mockBluetoothScanJob } from './helpers/bluetooth';
import { expectFocused } from './helpers/focus';

type Dialog = {
  name: string;
  route: string;
  /** Brings the page to where the dialog can open; returns the opening control. */
  prepare: (page: Page) => Promise<Locator>;
  /** Where focus belongs once the dialog closes. Defaults to the opener. */
  returnTo?: (page: Page) => Locator;
  /** The dialog's own test id, or a test id inside it. */
  dialog: (page: Page) => Locator;
};

const byTestId = (id: string) => (page: Page) =>
  page.locator(`[role="dialog"][data-testid="${id}"]`);

const DIALOGS: Dialog[] = [
  {
    name: 'Bluetooth device table',
    route: '/security',
    prepare: async (page) => {
      await mockBluetoothScanJob(page);
      await page.getByTestId('bluetooth-scan-button').click();
      const open = page.getByTestId('bluetooth-view-all');
      await expect(open).toBeVisible();
      return open;
    },
    dialog: (page) =>
      page.locator('[role="dialog"]').filter({ has: page.getByTestId('bluetooth-modal') }),
  },
  {
    name: 'discovery table',
    route: '/path',
    prepare: async (page) => page.getByTestId('discovery-card-maximize'),
    dialog: byTestId('discovery-modal'),
  },
  {
    name: 'log viewer',
    route: '/logs',
    prepare: async (page) => page.getByTestId('logs-card-maximize'),
    dialog: byTestId('log-viewer-modal'),
  },
  {
    // "Manage profiles" is a button in the Profiles section of Settings >
    // General; the drawer stays open under the manager, so focus returns to it.
    name: 'profile manager',
    route: '/link',
    prepare: async (page) => {
      await page.getByTestId('rail-settings').click();
      await page.getByRole('tab', { name: 'General' }).click();
      await page.getByTestId('profiles-settings-section').getByRole('button').first().click();
      return page.getByTestId('settings-profile-manage');
    },
    returnTo: (page) => page.getByTestId('settings-profile-manage'),
    dialog: byTestId('profile-modal'),
  },
];

/**
 * A focused control's tooltip takes the first Escape (WCAG 1.4.13: content
 * shown on focus is dismissable without moving focus), so the dialog may need
 * a second one. Both steps are asserted, not just the end state.
 */
async function closeWithEscape(page: Page, dialog: Locator): Promise<void> {
  // A bubble whose trigger has lost focus is still on screen until React
  // renders its close, which under load is a few keypresses late. An Escape
  // sent then belongs to the dialog, not the bubble, so wait until the only
  // bubble shown is the focused control's, or none.
  await expect
    .poll(() =>
      page.evaluate(() => {
        const described = document.activeElement?.getAttribute('aria-describedby')?.split(' ');
        return [...document.querySelectorAll('[role="tooltip"]')]
          .filter((bubble) => getComputedStyle(bubble).visibility === 'visible')
          .every((bubble) => described?.includes(bubble.id));
      }),
    )
    .toBe(true);
  const tooltip = page.getByRole('tooltip');
  if ((await tooltip.count()) > 0) {
    await page.keyboard.press('Escape');
    await expect(tooltip).toHaveCount(0);
    await expect(dialog).toBeVisible();
  }
  // A tooltip that opens between the check and the key takes this Escape, so
  // press again until the dialog is gone.
  await expect(async () => {
    if (await dialog.isVisible()) {
      await page.keyboard.press('Escape');
    }
    await expect(dialog).toBeHidden({ timeout: 1000 });
  }).toPass({ timeout: 10_000 });
}

test.use({ storageState: AUTH_STORAGE_STATE });

test.beforeEach(async ({ page }) => {
  await disableAnimations(page);
  await page.emulateMedia({ reducedMotion: 'reduce' });
  await page.addInitScript({ content: axe.source });
  await page.setViewportSize({ width: 1440, height: 900 });
});

for (const { name, route, prepare, returnTo, dialog } of DIALOGS) {
  test(`the ${name} passes axe, traps Tab and restores focus on Escape`, async ({ page }) => {
    await page.goto(route);
    await expect(page.getByTestId('page-header-title')).toBeVisible();
    const opener = await prepare(page);
    await opener.focus();
    await page.keyboard.press('Enter');
    await expect(dialog(page)).toBeVisible();
    await page.waitForLoadState('networkidle');

    expect(await axeViolations(page)).toEqual([]);

    for (const key of ['Tab', 'Shift+Tab']) {
      for (let presses = 0; presses < 30; presses++) {
        await page.keyboard.press(key);
        expect(
          await dialog(page).evaluate((root) => root.contains(document.activeElement)),
          `${key} #${presses + 1} left the ${name}`,
        ).toBe(true);
      }
    }

    await closeWithEscape(page, dialog(page));
    await expectFocused((returnTo ?? (() => opener))(page));
  });
}

test('the profile editor passes axe and returns focus to the profile manager', async ({ page }) => {
  await page.goto('/link');
  await expect(page.getByTestId('page-header-title')).toBeVisible();
  await page.getByTestId('rail-settings').click();
  await page.getByRole('tab', { name: 'General' }).click();
  await page.getByTestId('profiles-settings-section').getByRole('button').first().click();
  await page.getByTestId('settings-profile-manage').click();
  const create = page.getByTestId('profile-create');
  await create.focus();
  await page.keyboard.press('Enter');
  const editor = byTestId('profile-editor')(page);
  await expect(editor).toBeVisible();

  expect(await axeViolations(page, { within: '[data-testid="profile-editor"]' })).toEqual([]);
  for (let presses = 0; presses < 20; presses++) {
    await page.keyboard.press('Tab');
    expect(
      await editor.evaluate((root) => root.contains(document.activeElement)),
      `Tab #${presses + 1} left the profile editor`,
    ).toBe(true);
  }

  // Escape closes the editor only; the manager it was opened from stays.
  await closeWithEscape(page, editor);
  await expect(byTestId('profile-modal')(page)).toBeVisible();
  await expectFocused(create);
});

// Nothing opened the vulnerability details until the CVE badge became its
// opener (#2640), so this is the first time a browser has reached it. The
// devices and the findings are mocked: a test host has no CVE data.
test('the vulnerability details pass axe and return focus to the CVE badge', async ({ page }) => {
  const findings = {
    deviceIp: '10.44.10.7',
    hostname: 'sw-core-01',
    vendor: 'Cisco',
    product: 'IOS',
    version: '15.2',
    scanTime: new Date().toISOString(),
    vulnerabilities: [
      {
        cveId: 'CVE-2026-0002',
        description: 'Remote code execution in the web UI.',
        severity: 'CRITICAL',
        score: 9.8,
        published: '2026-01-01T00:00:00Z',
        modified: '2026-01-01T00:00:00Z',
        references: ['https://nvd.nist.gov/vuln/detail/CVE-2026-0002'],
        affectedCpe: '',
      },
    ],
  };
  const devices = [
    {
      ip: '10.44.10.7',
      mac: '00:1b:21:aa:bb:01',
      hostname: 'sw-core-01',
      discoveryMethod: ['arp'],
      lastSeen: new Date().toISOString(),
      isLocal: true,
      vulnerabilities: findings,
    },
  ];
  await page.route('**/api/v1/security/devices', (route) => route.fulfill({ json: { devices } }));
  await page.route('**/api/v1/security/vulnerabilities/device?*', (route) =>
    route.fulfill({ json: findings }),
  );

  await page.goto('/path');
  await expect(page.getByTestId('page-header-title')).toBeVisible();
  await page.getByTestId('discovery-card-maximize').focus();
  await page.keyboard.press('Enter');
  const table = byTestId('discovery-modal')(page);
  await expect(table).toBeVisible();

  const badge = table.getByRole('button', { name: 'Show vulnerabilities for sw-core-01' });
  await badge.focus();
  await page.keyboard.press('Enter');
  const details = page.getByRole('dialog', { name: 'Vulnerability Report' });
  await expect(details.getByText('CVE-2026-0002')).toBeVisible();

  expect(await axeViolations(page, { within: '[data-testid="modal"]' })).toEqual([]);
  for (let presses = 0; presses < 20; presses++) {
    await page.keyboard.press('Tab');
    expect(
      await details.evaluate((root) => root.contains(document.activeElement)),
      `Tab #${presses + 1} left the vulnerability details`,
    ).toBe(true);
  }

  // Escape closes the details only; the discovery table stays open.
  await closeWithEscape(page, details);
  await expect(table).toBeVisible();
  await expectFocused(badge);
});

// Rescan took `disabled` once its scan began, and a disabled control cannot
// hold focus: the press that started the scan dropped focus onto the body,
// and the trap pulled it back to the first control a frame later. A Tab walk
// that reached Rescan just as the link-up auto-run started a scan failed the
// same way (#2996). The status poll is held at scanning so the state cannot
// clear before the assertion.
test('Rescan keeps keyboard focus while its scan runs', async ({ page }) => {
  await page.route('**/api/v1/security/devices/status', (route) =>
    route.fulfill({ json: { scanning: true } }),
  );
  await page.goto('/path');
  await expect(page.getByTestId('page-header-title')).toBeVisible();
  await page.getByTestId('discovery-card-maximize').focus();
  await page.keyboard.press('Enter');
  await expect(byTestId('discovery-modal')(page)).toBeVisible();

  const rescan = page.getByTestId('discovery-rescan');
  await rescan.focus();
  await page.keyboard.press('Enter');

  await expect(rescan).toContainText('Scanning');
  await expectFocused(rescan);
  await expect(rescan).toHaveAttribute('aria-disabled', 'true');
});

// The list is newest first, yet its "Scroll to latest" button and its
// auto-scroll both went to the bottom, which holds the oldest entry. The button
// appeared and vanished with the scroll position, so a Tab onto it as focus
// scrolled the last row into view landed on a removed control, and pressing it
// removed it under its own focus (#2996). Forty entries overflow the list here.
test('the log viewer opens at the newest entry and keeps Tab inside a long list', async ({
  page,
}) => {
  const start = Date.parse('2026-10-05T03:00:00Z');
  const logs = Array.from({ length: 40 }, (_, i) => ({
    timestamp: new Date(start - i * 1000).toISOString(),
    level: 'INFO',
    layer: 'backend',
    message: `entry ${i}`,
  }));
  await page.route('**/api/v1/reporting/logs/recent?*', (route) =>
    route.fulfill({ json: { logs } }),
  );
  await page.setViewportSize({ width: 1440, height: 600 });
  await page.goto('/logs');
  await expect(page.getByTestId('page-header-title')).toBeVisible();
  await page.getByTestId('logs-card-maximize').focus();
  await page.keyboard.press('Enter');
  const viewer = byTestId('log-viewer-modal')(page);
  await expect(viewer).toBeVisible();

  const entries = page.getByTestId('log-viewer-entries');
  await expect(entries.getByRole('button', { name: /entry 39/ })).toBeAttached();
  expect(
    await entries.evaluate((list) => ({
      overflows: list.scrollHeight > list.clientHeight,
      scrollTop: list.scrollTop,
    })),
  ).toEqual({ overflows: true, scrollTop: 0 });
  await expect(entries.getByRole('button', { name: /entry 0\b/ })).toBeInViewport();

  for (let presses = 0; presses < 70; presses++) {
    await page.keyboard.press('Tab');
    expect(
      await viewer.evaluate((root) => root.contains(document.activeElement)),
      `Tab #${presses + 1} left the log viewer`,
    ).toBe(true);
  }
});
