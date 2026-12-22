import { expect } from '@playwright/test';
import { sidebarSettingsButton } from './helpers/auth';
import { confirmInDialog, test } from './helpers/own-daemon';

/**
 * A personal access token from Settings: created, used by a client that has
 * no session, and refused as soon as it is revoked.
 */
test('a token works from the moment it is created until it is revoked', async ({
  page,
  playwright,
  baseURL,
}) => {
  await page.goto('/');
  await expect(page.getByTestId('page-header-title')).toBeVisible();
  await sidebarSettingsButton(page).click();
  const drawer = page.getByTestId('settings-drawer');
  await page.getByRole('tab', { name: 'Account' }).click();
  await drawer.getByRole('button', { name: 'API Tokens' }).click();

  const name = `e2e-token-${Date.now()}`;
  await drawer.getByTestId('api-token-name').fill(name);
  await drawer.getByTestId('api-token-create').click();
  await confirmInDialog(page);
  const secret = (await drawer.getByTestId('api-token-secret').textContent()) ?? '';
  expect(secret).toMatch(/^sd_pat_/);

  const client = await playwright.request.newContext({
    baseURL,
    ignoreHTTPSErrors: true,
    storageState: { cookies: [], origins: [] },
    extraHTTPHeaders: { Authorization: `Bearer ${secret}` },
  });
  try {
    const used = await client.get('/api/v1/users/me');
    expect(used.status()).toBe(200);
    expect(await used.json()).toMatchObject({ username: 'admin' });

    // The secret is shown once: dismissing it leaves only the row.
    await drawer.getByTestId('api-token-saved').click();
    await expect(drawer.getByTestId('api-token-secret')).toHaveCount(0);

    const row = drawer.getByRole('row').filter({ hasText: name });
    await row.getByTestId(/^api-token-revoke-/).click();
    await page
      .getByRole('dialog', { name: new RegExp(name) })
      .getByRole('button', { name: 'Revoke' })
      .click();
    await confirmInDialog(page);
    await expect(row.getByTestId(/^api-token-revoke-/)).toHaveCount(0);

    expect((await client.get('/api/v1/users/me')).status()).toBe(401);
  } finally {
    await client.dispose();
  }
});
