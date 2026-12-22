import { expect } from '@playwright/test';
import { test } from './fixtures';

/**
 * Seed serves HTTPS only. A plaintext request to its port is redirected, so a
 * user who types the address without https:// still reaches the sign-in page.
 */
test.use({ storageState: { cookies: [], origins: [] } });

test('an http:// address lands on the sign-in page over https', async ({ page, baseURL }) => {
  const secure = new URL('/', baseURL);
  const plain = new URL(secure);
  plain.protocol = 'http:';

  await page.goto(plain.href);

  await expect(page.getByTestId('login-title')).toBeVisible();
  expect(new URL(page.url()).origin).toBe(secure.origin);
});
