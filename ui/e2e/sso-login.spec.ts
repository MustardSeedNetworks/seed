import { expect, test } from '@playwright/test';
import type { SSOProvidersResponse } from '../src/types/generated/sso-providers-response';

/**
 * Single sign-on on the sign-in page (msn-owner-decisions §33): one button per
 * provider the server lists, which starts the handshake for that provider, and
 * the refusal the callback redirects back with. The handshake itself is covered
 * against an in-process identity provider in internal/api/sso_internal_test.go.
 */

test.use({ storageState: { cookies: [], origins: [] } });

test('offers each listed provider and starts its handshake', async ({ page }) => {
  const providers: SSOProvidersResponse = {
    providers: [{ id: 'corp', displayName: 'Corp SSO' }],
  };
  await page.route(/\/api\/v1\/sso\/providers$/, (route) => route.fulfill({ json: providers }));
  await page.route(/\/api\/v1\/sso\/login\?/, (route) =>
    route.fulfill({ contentType: 'text/html', body: '<p>identity provider</p>' }),
  );

  await page.goto('/');
  const button = page.getByTestId('login-sso-corp');
  await expect(button).toHaveText('Sign in with Corp SSO');

  const started = page.waitForRequest(/\/api\/v1\/sso\/login\?provider=corp$/);
  await button.click();
  await started;
});

test('shows why a single sign-on was refused', async ({ page }) => {
  await page.route(/\/api\/v1\/sso\/providers$/, (route) =>
    route.fulfill({ json: { providers: [] } satisfies SSOProvidersResponse }),
  );

  await page.goto('/?sso_error=Your%20groups%20do%20not%20grant%20access%20to%20Seed.');
  await expect(page.getByTestId('login-action-error')).toContainText(
    'Your groups do not grant access to Seed.',
  );
  await expect(page.getByTestId('login-submit')).toBeVisible();
});
