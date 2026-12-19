import { skipSetupWizard } from '@mustardseednetworks/ui-shared/e2e/auth';
import { type BrowserContext, expect, type Page } from '@playwright/test';
import { test } from './fixtures';
import { sidebarSettingsButton, TEST_CREDENTIALS } from './helpers/auth';

/**
 * Step-up for host actions (D-SEED-124): changing this computer's network
 * settings asks for the signed-in user's password again. The real server
 * refuses the first request and grants the step-up; only the retried MTU
 * request, the one carrying the token, is answered here, so the run never
 * changes the test host's MTU.
 */

async function openMtuControl(page: Page): Promise<void> {
  await skipSetupWizard(page);
  await page.goto('/');
  await expect(page.getByTestId('page-header-title')).toBeVisible({ timeout: 10000 });
  await sidebarSettingsButton(page).click();
  await expect(page.getByTestId('settings-drawer')).toBeVisible({ timeout: 5000 });
  await page
    .getByRole('tab', { name: /network/i })
    .first()
    .click();
  const section = page.getByTestId('network-settings-section');
  await section.getByRole('button', { expanded: false }).first().click();
  await section.getByTestId('mtu-input').fill('1400');
}

test.describe('Step-up for host actions', () => {
  test('asks for the password, then applies the change with the token', async ({ page }) => {
    let tokenSent: string | null = null;
    await page.route('**/api/v1/network/mtu', async (route) => {
      tokenSent = route.request().headers()['x-seed-step-up'] ?? null;
      if (tokenSent === null) {
        await route.continue();
        return;
      }
      await route.fulfill({ status: 200, json: { success: true, mtu: 1400 } });
    });
    await openMtuControl(page);

    await page.getByTestId('mtu-apply').click();
    const dialog = page.getByTestId('step-up-dialog');
    await expect(dialog).toBeVisible();
    await dialog.getByTestId('step-up-password').fill(TEST_CREDENTIALS.password);
    await dialog.getByTestId('step-up-confirm').click();

    await expect(dialog).toBeHidden();
    expect(tokenSent).not.toBeNull();
    await expect(page.getByTestId('mtu-action-error')).toHaveCount(0);
  });

  test('a wrong password stays on the field; cancel changes nothing', async ({ page }) => {
    let tokensSent = 0;
    await page.route('**/api/v1/network/mtu', async (route) => {
      if (route.request().headers()['x-seed-step-up']) {
        tokensSent += 1;
      }
      await route.continue();
    });
    await openMtuControl(page);

    await page.getByTestId('mtu-apply').click();
    const dialog = page.getByTestId('step-up-dialog');
    await dialog.getByTestId('step-up-password').fill('not-the-password');
    await dialog.getByTestId('step-up-confirm').click();
    await expect(dialog.getByTestId('step-up-password')).toHaveAttribute('aria-invalid', 'true');

    await dialog.getByTestId('step-up-cancel').click();
    await expect(dialog).toBeHidden();
    await expect(page.getByTestId('mtu-action-error')).toBeVisible();
    expect(tokensSent).toBe(0);
  });
});

/**
 * An account single sign-on created has no password: it re-confirms at its
 * identity provider in a popup (ADR 0036). The provider round trip itself is
 * covered against an in-process provider in internal/api/stepup_sso_internal_test.go;
 * here the provider page and the step-up routes are stood in for, so the
 * dialog's popup handling runs in a real browser.
 */
const IDP_AUTHORIZE = 'https://idp.example.test/authorize';

type ProviderAnswer = 'done' | 'failed' | 'none';

/**
 * Stands in for an SSO account's step-up. The provider page sends the popup
 * back to Seed's `/?sso_step_up=<answer>`, as the callback does; claims are
 * pending until then, and granted or refused after. 'none' never answers.
 */
async function mockSSOStepUp(
  context: BrowserContext,
  appOrigin: string,
  answer: ProviderAnswer,
): Promise<void> {
  let answered = false;
  await context.route('**/api/v1/auth/step-up/method', (route) =>
    route.fulfill({ json: { method: 'sso', provider: 'Corp' } }),
  );
  await context.route('**/api/v1/auth/step-up/sso', (route) =>
    route.fulfill({
      json: { authUrl: `${IDP_AUTHORIZE}?prompt=login`, state: 'st-1', claimSecret: 'cs-1' },
    }),
  );
  await context.route(`${IDP_AUTHORIZE}**`, (route) => {
    if (answer === 'none') {
      return route.fulfill({ contentType: 'text/html', body: '<p>identity provider</p>' });
    }
    answered = true;
    // WebKit cannot fulfill a route with a redirect status, so the page
    // sends the window back itself.
    const back = JSON.stringify(`${appOrigin}/?sso_step_up=${answer}`);
    return route.fulfill({
      contentType: 'text/html',
      body: `<script>location.replace(${back})</script>`,
    });
  });
  await context.route('**/api/v1/auth/step-up/sso/claim', (route) => {
    expect(route.request().postDataJSON()).toEqual({ state: 'st-1', claimSecret: 'cs-1' });
    if (!answered) {
      return route.fulfill({
        status: 409,
        json: { code: 'conflict', message: 'Your identity provider has not confirmed you yet.' },
      });
    }
    if (answer === 'failed') {
      return route.fulfill({
        status: 403,
        json: { code: 'permission_denied', message: 'Your identity provider did not confirm you.' },
      });
    }
    return route.fulfill({ json: { token: 'sso-grant', expiresAt: '2099-01-01T00:00:00Z' } });
  });
}

test.describe('Step-up for single sign-on accounts', () => {
  test('confirms at the provider in a popup, then applies the change', async ({
    page,
    baseURL,
  }) => {
    await mockSSOStepUp(page.context(), new URL(baseURL ?? '').origin, 'done');
    let tokenSent: string | null = null;
    await page.route('**/api/v1/network/mtu', async (route) => {
      tokenSent = route.request().headers()['x-seed-step-up'] ?? null;
      if (tokenSent === null) {
        await route.continue();
        return;
      }
      await route.fulfill({ status: 200, json: { success: true, mtu: 1400 } });
    });
    await openMtuControl(page);

    await page.getByTestId('mtu-apply').click();
    const dialog = page.getByTestId('step-up-dialog');
    await expect(dialog.getByTestId('step-up-password')).toHaveCount(0);
    const popupOpened = page.waitForEvent('popup');
    await dialog.getByTestId('step-up-sso-continue').click();
    const popup = await popupOpened;

    await expect(dialog).toBeHidden({ timeout: 15000 });
    expect(tokenSent).toBe('sso-grant');
    await expect(page.getByTestId('mtu-action-error')).toHaveCount(0);
    // The dialog closes the window on success; it may already be gone.
    await expect.poll(() => popup.isClosed()).toBe(true);
  });

  test('a provider refusal ends the wait with an error', async ({ page, baseURL }) => {
    await mockSSOStepUp(page.context(), new URL(baseURL ?? '').origin, 'failed');
    await openMtuControl(page);

    await page.getByTestId('mtu-apply').click();
    const dialog = page.getByTestId('step-up-dialog');
    await dialog.getByTestId('step-up-sso-continue').click();

    await expect(dialog.getByTestId('step-up-error')).toContainText(
      'Your identity provider did not confirm you.',
      { timeout: 15000 },
    );
    await expect(dialog.getByTestId('step-up-sso-waiting')).toHaveCount(0);
    await dialog.getByTestId('step-up-cancel').click();
    await expect(dialog).toBeHidden();
  });

  test('a closed popup says so, and Cancel ends the wait', async ({ page, baseURL }) => {
    await mockSSOStepUp(page.context(), new URL(baseURL ?? '').origin, 'none');
    await openMtuControl(page);

    await page.getByTestId('mtu-apply').click();
    const dialog = page.getByTestId('step-up-dialog');
    const popupOpened = page.waitForEvent('popup');
    await dialog.getByTestId('step-up-sso-continue').click();
    const popup = await popupOpened;
    await expect(dialog.getByTestId('step-up-sso-waiting')).toBeVisible();
    await expect(dialog.getByTestId('step-up-cancel')).toBeEnabled();

    await popup.close();
    await expect(dialog.getByTestId('step-up-sso-closed')).toBeVisible({ timeout: 10000 });
    await dialog.getByTestId('step-up-cancel').click();
    await expect(dialog).toBeHidden();
    await expect(page.getByTestId('mtu-action-error')).toBeVisible();
  });
});
