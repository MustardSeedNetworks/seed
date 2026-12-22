/**
 * route-identity.spec.ts — a route names itself the same way everywhere.
 *
 * Navigation labels used to be defined in three places and disagree (#2645):
 * the locale file gave `/network` an eyebrow naming one group while the rail
 * filed it under another; `Breadcrumbs.tsx` hard-coded a label map that
 * knew nine of the eleven routes, so `/polling-targets` fell through to a
 * de-slugged segment and read "Polling Targets" over an H1 of "Polling
 * targets"; and `document.title` was never set per route at all, so every tab,
 * bookmark and history entry read the bare product name.
 *
 * All three now derive from `pageRegistry`. The unit tests
 * (`navGroups.test.ts`, `pageRegistry.test.tsx`) pin the data; this asserts
 * what the operator actually sees in a browser, which is the part a data-level
 * test cannot reach — `document.title` in particular is set by an effect and
 * has no rendered representation.
 */

import { AUTH_STORAGE_STATE, disableAnimations } from '@mustardseednetworks/ui-shared/e2e/auth';
import { type APIRequestContext, expect } from '@playwright/test';
import { test } from './fixtures';
import { sidebarSettingsButton } from './helpers/auth';

/**
 * Every page in `pageRegistry`, with the label the registry resolves for it.
 * A subset would only prove the subset — and the three routes the old label
 * map was missing are exactly the ones worth asserting.
 */
const PAGES = [
  { path: '/dashboard', label: 'Dashboard', group: 'Overview' },
  { path: '/alerts', label: 'Alerts', group: 'Overview' },
  { path: '/link', label: 'Link', group: 'This device' },
  { path: '/network', label: 'Connectivity', group: 'This device' },
  { path: '/wifi', label: 'Wi-Fi', group: 'This device' },
  { path: '/path', label: 'Discover & Trace', group: 'Tests' },
  { path: '/performance', label: 'Performance', group: 'Tests' },
  { path: '/security', label: 'Security', group: 'Tests' },
  // The group shares the page's name, so the crumb is not repeated.
  { path: '/polling-targets', label: 'Devices', group: null },
  { path: '/device-configs', label: 'Device configs', group: 'Devices' },
  { path: '/windows-inventory', label: 'Windows inventory', group: 'Devices' },
  { path: '/lifecycle', label: 'Hardware lifecycle', group: 'Devices' },
  { path: '/topology', label: 'Topology', group: 'Network monitoring' },
  { path: '/interfaces', label: 'Interfaces', group: 'Network monitoring' },
  { path: '/flows', label: 'Flows', group: 'Network monitoring' },
  { path: '/ip-sla', label: 'IP SLA', group: 'Network monitoring' },
  { path: '/ipam', label: 'IP address usage', group: 'Network monitoring' },
  { path: '/reports', label: 'Reports', group: 'Results & reports' },
  { path: '/logs', label: 'Logs', group: 'System' },
];

test.use({ storageState: AUTH_STORAGE_STATE });

async function putIdentity(
  request: APIRequestContext,
  identity: { name: string; location: string },
): Promise<{ status: number; body: unknown }> {
  const csrf = await request.get('/api/v1/auth/csrf');
  expect(csrf.status(), 'GET /api/v1/auth/csrf').toBe(200);
  const { token } = (await csrf.json()) as { token: string };
  const response = await request.put('/api/v1/settings', {
    headers: { 'X-CSRF-Token': token },
    data: { identity },
  });
  return { status: response.status(), body: await response.json() };
}

test.describe('a route names itself the same way everywhere', () => {
  // The device-name case below renames the daemon every page reads, which
  // changes the title the per-route cases assert. Serial keeps it from
  // running between them; it restores the empty identity when it is done.
  test.describe.configure({ mode: 'serial' });

  for (const { path, label, group } of PAGES) {
    test(`${path} titles the tab and the breadcrumb with its own label`, async ({ page }) => {
      await disableAnimations(page);
      await page.goto(path, { waitUntil: 'domcontentloaded' });
      await expect(page.getByTestId('page-header-title')).toBeVisible({ timeout: 20000 });

      // The tab. Nothing set this per route before; it read the bare product
      // name on all eleven, so several open tabs were indistinguishable. The
      // suffix is asserted too: it is the one place the product name reaches
      // the browser chrome, and UI-SEED-9 dropped the article from it.
      await expect(page).toHaveTitle(`${label} · Seed`);

      // The breadcrumb's last crumb is the current page, and it has to be the
      // same string as the label — not a de-slugged URL segment.
      const crumbs = page.getByRole('navigation', { name: 'Breadcrumb' });
      await expect(crumbs.getByRole('listitem')).toHaveText(
        group === null ? ['Home', label] : ['Home', group, label],
      );
      await expect(crumbs.getByText(label, { exact: true })).toHaveAttribute(
        'aria-current',
        'page',
      );
      // The kicker over the title and the middle crumb are the same string:
      // the rail group the route sits under.
      await expect(page.getByTestId('page-header-eyebrow')).toHaveText(group ?? label);
    });
  }

  test('a named device carries its name in the rail, and the tab title stays the page and product', async ({
    page,
  }) => {
    await disableAnimations(page);
    await page.goto('/link', { waitUntil: 'domcontentloaded' });
    await expect(page.getByTestId('page-header-title')).toBeVisible({ timeout: 20000 });
    // Unnamed, the tab is page then product and the rail has no name line.
    await expect(page).toHaveTitle('Link · Seed');
    await expect(page.getByTestId('rail-device-name')).toHaveCount(0);

    try {
      await sidebarSettingsButton(page).click();
      await page.getByTestId('device-identity-settings-section').click();
      await page.getByTestId('device-identity-name').fill('seed-idf-3b');
      await page.getByTestId('device-identity-location').fill('Main Office, IDF 3B, Port 21');
      await page.getByTestId('device-identity-save').click();

      // The rail and the tab follow the save, with no reload.
      await expect(page.getByTestId('rail-device-name')).toHaveText('seed-idf-3b');
      await expect(page).toHaveTitle('Link · Seed');

      // It is the daemon's, not this browser's: a fresh load on another
      // route reads it back from the server.
      await page.goto('/network', { waitUntil: 'domcontentloaded' });
      await expect(page.getByTestId('page-header-title')).toBeVisible({ timeout: 20000 });
      await expect(page).toHaveTitle('Connectivity · Seed');
      await expect(page.getByTestId('rail-device-name')).toHaveText('seed-idf-3b');
      const settings = await page.request.get('/api/v1/settings');
      expect(await settings.json()).toMatchObject({
        identity: { name: 'seed-idf-3b', location: 'Main Office, IDF 3B, Port 21' },
      });

      // A name the tab title could not show as written is refused with the
      // reason, and the stored one stands.
      const refused = await putIdentity(page.request, { name: 'rack\n12', location: '' });
      expect(refused.status).toBe(400);
      expect(JSON.stringify(refused.body)).toContain('identity.name must be one line of text');
      const after = await page.request.get('/api/v1/settings');
      expect(await after.json()).toMatchObject({ identity: { name: 'seed-idf-3b' } });
    } finally {
      // Puts the daemon's identity back, so no later spec sees this rename.
      const cleared = await putIdentity(page.request, { name: '', location: '' });
      expect(cleared.status, 'PUT /api/v1/settings').toBe(200);
    }
  });

  test('the eyebrow over the title is the rail group the route sits in', async ({ page }) => {
    await disableAnimations(page);

    // /network is the case #2645 names: its eyebrow named one group while
    // the rail filed it under another.
    await page.goto('/network', { waitUntil: 'domcontentloaded' });
    await expect(page.getByTestId('page-header-title')).toBeVisible({ timeout: 20000 });
    await expect(page.getByTestId('page-header-eyebrow')).toHaveText('This device');

    await page.goto('/path', { waitUntil: 'domcontentloaded' });
    await expect(page.getByTestId('page-header-title')).toBeVisible({ timeout: 20000 });
    await expect(page.getByTestId('page-header-eyebrow')).toHaveText('Tests');
  });
});
