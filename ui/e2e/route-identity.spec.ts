/**
 * route-identity.spec.ts — a device's name reaches the rail, and is the
 * daemon's rather than the browser's.
 *
 * What each route calls itself in the tab, the breadcrumb and the kicker is
 * asserted for every page in `app.shell.test.tsx`. This is the part that needs
 * the daemon: the name is saved by `PUT /api/v1/settings`, validated there,
 * and read back on a fresh load. It renames the daemon every page reads, so it
 * restores the empty identity when it is done.
 */

import { AUTH_STORAGE_STATE, disableAnimations } from '@mustardseednetworks/ui-shared/e2e/auth';
import { type APIRequestContext, expect } from '@playwright/test';
import { test } from './fixtures';
import { sidebarSettingsButton } from './helpers/auth';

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
