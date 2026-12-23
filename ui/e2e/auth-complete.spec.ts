import { AUTH_STORAGE_STATE, disableAnimations } from '@mustardseednetworks/ui-shared/e2e/auth';
import { expect, type Page } from '@playwright/test';
import { test } from './fixtures';
import { loginAndAwaitDashboard, TEST_CREDENTIALS } from './helpers/auth';

/**
 * Complete Authentication Lifecycle E2E Tests
 *
 * Comprehensive tests for the entire authentication flow:
 * - Login with valid/invalid credentials
 * - Logout functionality (desktop and mobile)
 * - Session token management and cleanup
 * - Session expiry handling
 * - Token refresh mechanism
 * - Protected route access control
 * - Remember me functionality (if implemented)
 *
 * These tests verify that authentication works correctly across all scenarios
 * and that sessions are properly managed throughout the application lifecycle.
 *
 * Opts out of the suite-wide authenticated storageState so each test
 * starts from a clean unauthenticated context.
 */

test.use({
  storageState: { cookies: [], origins: [] },
  // #2343: the suite-wide `on-first-retry` discards the first attempt's
  // trace, and the first attempt is the only one this file has ever
  // failed on -- the retry passes, so every investigation so far has had
  // a network log of a passing run and none of the failing one. The
  // failure screenshot cannot substitute: it is taken at teardown after
  // the test timeout, when a WebKit page already tearing down captures
  // blank whatever it showed.
  trace: 'retain-on-failure',
});

/** Saves the default dashboard layout in tab, which needs a live session and its CSRF token. */
async function saveDashboard(tab: Page): Promise<void> {
  await tab.getByTestId('dashboard-customize').click();
  await tab.getByTestId('dashboard-reset').click();
  const saved = tab.waitForResponse(
    (r) => r.url().endsWith('/users/me/dashboard') && r.request().method() === 'PUT' && r.ok(),
  );
  await tab.getByTestId('dashboard-save').click();
  await saved;
  await expect(tab.getByTestId('dashboard-editor')).toBeHidden();
}

test.describe('Complete Authentication Lifecycle', () => {
  // No outer-level beforeEach: each test already starts in a fresh
  // browser context with cookies/origins cleared by the file-wide
  // `test.use` above, so the legacy `localStorage.clear()` +
  // `page.reload()` ritual is redundant. Each inner describe owns its
  // own setup — the Logout Flow describe in particular overrides the
  // storageState to start authenticated via the global-setup session
  // instead of driving a form login per test (which would otherwise
  // hit the 5/15-min rate limiter).

  test.describe('Login Flow', () => {
    test('should display login form when not authenticated', async ({ page }) => {
      await page.goto('/');

      // Verify login form elements are present
      await expect(page.getByTestId('login-title')).toBeVisible();
      await expect(page.getByLabel(/username/i)).toBeVisible();
      await expect(page.getByLabel(/password/i)).toBeVisible();
      await expect(page.getByTestId('login-submit')).toBeVisible();

      // A fresh login page carries no error and no default-credential hint:
      // there are no default credentials (first-run setup forces them).
      await expect(page.getByTestId('login-action-error')).toHaveCount(0);
      await expect(page.getByText(/admin \/ seed/i)).toHaveCount(0);
    });

    test('the sign-in page asks for nothing that needs a session', async ({ page }) => {
      const asked: string[] = [];
      page.on('request', (request) => {
        const path = new URL(request.url()).pathname;
        if (path.startsWith('/api/')) {
          asked.push(path);
        }
      });
      await page.goto('/');
      await expect(page.getByTestId('login-title')).toBeVisible();
      const forgot = await page.getByTestId('forgot-password').boundingBox();
      const username = await page.getByTestId('login-username').boundingBox();
      expect(forgot?.x).toBe(username?.x);

      // A failed profile request used to retry after 1, 2 and 4 seconds, each
      // retry with a refresh of its own.
      await page.waitForTimeout(8_000);
      expect(asked.filter((path) => path.endsWith('/auth/refresh'))).toHaveLength(1);
      expect(asked.filter((path) => /profiles|settings/.test(path))).toEqual([]);
    });

    test('should show error with invalid credentials', async ({ page }) => {
      await page.goto('/');

      // Attempt login with invalid credentials
      await page.getByLabel(/username/i).fill('wronguser');
      await page.getByLabel(/password/i).fill('wrongpassword');
      await page.getByTestId('login-submit').click();

      // Verify error message displays
      await expect(page.getByRole('alert')).toBeVisible({
        timeout: 5000,
      });

      // Verify still on login page
      await expect(page.getByLabel(/username/i)).toBeVisible();
    });

    test('should login successfully with valid credentials', async ({ page }) => {
      await page.goto('/');

      // Login with valid credentials and wait for the dashboard.
      await loginAndAwaitDashboard(page);

      // Verify URL changed from root
      expect(page.url()).not.toBe('http://localhost:5173/');
    });

    // The form clears a refused password and keeps the username to retry.
    test('failed login keeps the user on the login surface', async ({ page }) => {
      await page.goto('/');

      await page.getByLabel(/username/i).fill(TEST_CREDENTIALS.username);
      await page.getByLabel(/password/i).fill('wrongpassword');
      await page.getByTestId('login-submit').click();

      await expect(page.getByRole('alert')).toBeVisible({ timeout: 5000 });

      // Still unauthenticated — no redirect past the login surface.
      await expect(page.getByTestId('login-title')).toBeVisible();
      // Username survives so the user can correct just the password.
      await expect(page.getByLabel(/username/i)).toHaveValue(TEST_CREDENTIALS.username);
      await expect(page.getByLabel(/password/i)).toHaveValue('');
    });
  });

  test.describe('Logout Flow', () => {
    // PR-1 (E2E hardening): override the file-wide unauthenticated
    // storage with the global-setup authenticated session. The previous
    // per-test form-login beforeEach drove 5 real logins per browser
    // per run from this describe alone (×2 browsers ×CI retries =
    // 20–30 form logins), tripping the 5/15-min rate limiter and
    // cascading lockouts across the rest of the suite. Switching to
    // storageState collapses that to zero new logins — the single
    // login from e2e/global-setup.ts is reused.
    test.use({ storageState: AUTH_STORAGE_STATE });

    test.beforeEach(async ({ page }) => {
      // PR-1.3: mock /api/v1/auth/logout (and the legacy unprefixed
      // route) so the request still fires (tests that assert the call
      // happens still pass) but the backend doesn't actually invalidate
      // the storageState token. Without this mock, the first Logout
      // test invalidates the shared session on the real backend; every
      // subsequent test loads the same now-stale token, the SPA's next
      // /api/v1/status call gets 401, and the SPA's mid-test redirect
      // to login detaches the dropdown panel before .click() can land.
      // PR-1.2's explicit toBeVisible passed because the button WAS
      // visible for a moment — then the SPA navigated and the button
      // was DOM-detached. Mocking lets every Logout test keep the same
      // valid token while still exercising the client-side flow.
      // The cookies stay good for the same reason, so once signed out the
      // page's session check and refresh are answered as a dead session's.
      await page.route(/\/api(\/v1)?\/auth\/logout$/, async (route) => {
        await page.route(/\/api\/v1\/(users\/me|auth\/refresh)$/, (check) =>
          check.fulfill({ status: 401, contentType: 'application/json', body: '{}' }),
        );
        await route.fulfill({ status: 200, contentType: 'application/json', body: '{}' });
      });

      await disableAnimations(page);
      await page.goto('/');
      // Authenticated session lands on the dashboard; wait for it
      // before each test exercises the logout action.
      await expect(page.getByTestId('page-header-title')).toBeVisible({
        timeout: 10000,
      });
    });

    test('should logout successfully on desktop', async ({ page }) => {
      // Find and click logout button
      // PR-1.2: explicit visibility settle. Playwright's .click()
      // auto-wait races React's re-render that mounts the dropdown —
      // the locator resolves but its retried actionability check
      // times out on stability before the action fires. Awaiting
      // toBeVisible() forces the auto-wait to land on the same
      // settled render pass that mounted the button.
      const logoutButton = page.getByTestId('rail-sign-out');
      await expect(logoutButton).toBeVisible({ timeout: 5000 });

      await logoutButton.click();

      // Verify redirect to login page
      await expect(page.getByTestId('login-title')).toBeVisible({
        timeout: 5000,
      });
      await expect(page.getByLabel(/username/i)).toBeVisible();
      await expect(page.getByLabel(/password/i)).toBeVisible();
    });

    test('should verify POST /api/auth/logout is called', async ({ page }) => {
      // Setup request interception
      const logoutRequests: { method: string; url: string }[] = [];
      page.on('request', (request) => {
        // Match both /api/auth/logout (legacy) and /api/v1/auth/logout (current).
        if (/\/api(\/v1)?\/auth\/logout/.test(request.url())) {
          logoutRequests.push({
            method: request.method(),
            url: request.url(),
          });
        }
      });

      // Click logout
      // PR-1.2: explicit visibility settle. Playwright's .click()
      // auto-wait races React's re-render that mounts the dropdown —
      // the locator resolves but its retried actionability check
      // times out on stability before the action fires. Awaiting
      // toBeVisible() forces the auto-wait to land on the same
      // settled render pass that mounted the button.
      const logoutButton = page.getByTestId('rail-sign-out');
      await expect(logoutButton).toBeVisible({ timeout: 5000 });

      await logoutButton.click();

      // Wait for redirect
      await expect(page.getByTestId('login-title')).toBeVisible({
        timeout: 5000,
      });

      // Verify logout API was called
      expect(logoutRequests.length).toBeGreaterThan(0);
      expect(logoutRequests[0]?.method).toBe('POST');
    });

    test('should display empty login form after logout', async ({ page }) => {
      // Logout
      // PR-1.2: explicit visibility settle. Playwright's .click()
      // auto-wait races React's re-render that mounts the dropdown —
      // the locator resolves but its retried actionability check
      // times out on stability before the action fires. Awaiting
      // toBeVisible() forces the auto-wait to land on the same
      // settled render pass that mounted the button.
      const logoutButton = page.getByTestId('rail-sign-out');
      await expect(logoutButton).toBeVisible({ timeout: 5000 });

      await logoutButton.click();
      await expect(page.getByTestId('login-title')).toBeVisible({
        timeout: 5000,
      });

      // Verify form fields are empty
      const usernameField = page.getByLabel(/username/i);
      const passwordField = page.getByLabel(/password/i);

      const usernameValue = await usernameField.inputValue();
      const passwordValue = await passwordField.inputValue();

      expect(usernameValue).toBe('');
      expect(passwordValue).toBe('');
    });
  });

  test.describe('Session Expiry Handling', () => {
    test('should handle 401 unauthorized response gracefully', async ({ page }) => {
      // Login first
      await page.goto('/');
      await loginAndAwaitDashboard(page);

      // Mock expired session by intercepting API calls to return 401
      await page.route('**/api/**', (route) => {
        const url = route.request().url();
        // Don't intercept login/logout endpoints (match v1 + legacy), nor the
        // public setup status, which no session guards.
        if (/\/api(\/v1)?\/(auth\/(login|logout)|setup\/status)/.test(url)) {
          route.continue();
        } else {
          route.fulfill({
            status: 401,
            body: JSON.stringify({ error: 'Session expired' }),
            headers: { 'Content-Type': 'application/json' },
          });
        }
      });

      // Trigger an API call (reload page or wait for WebSocket/polling)
      await page.reload();

      // Should redirect to login (SPA observes 401 from /api/v1/users/me
      // and dumps the session). The login surface used to render BOTH
      // login-title AND a "Session expired" role=alert — using .or()
      // resolved to two elements and tripped strict mode, so this asserts
      // login-title directly.
      //
      // The alert is NOT implied here, and that comment was wrong after
      // #2643: the reload restarts the page, the probe is itself 401ed, so
      // no session is established and the client correctly declines to call
      // this an expiry. What this case proves is the redirect. That a real
      // expiry still says so is proved by src/stores/authStore.test.ts.
      await expect(page.getByTestId('login-title')).toBeVisible({
        timeout: 10000,
      });
    });

    test('should allow re-login after session expiry', async ({ page }) => {
      // Login first
      await page.goto('/');
      await loginAndAwaitDashboard(page);

      // Logout to simulate session expiry
      // PR-1.2: explicit visibility settle. Playwright's .click()
      // auto-wait races React's re-render that mounts the dropdown —
      // the locator resolves but its retried actionability check
      // times out on stability before the action fires. Awaiting
      // toBeVisible() forces the auto-wait to land on the same
      // settled render pass that mounted the button.
      const logoutButton = page.getByTestId('rail-sign-out');
      await expect(logoutButton).toBeVisible({ timeout: 5000 });

      await logoutButton.click();
      await expect(page.getByTestId('login-title')).toBeVisible({
        timeout: 5000,
      });

      // Login again and confirm the dashboard mounts.
      await loginAndAwaitDashboard(page);
    });
  });

  test.describe('Protected Routes', () => {
    test('should redirect to login when accessing protected route while logged out', async ({
      page,
    }) => {
      // Try to access root (protected dashboard)
      await page.goto('/');

      // Should show login form
      await expect(page.getByTestId('login-title')).toBeVisible({
        timeout: 5000,
      });
      await expect(page.getByLabel(/username/i)).toBeVisible();
    });

    test('should allow access to protected routes when authenticated', async ({ page }) => {
      // Login and land on the dashboard.
      await page.goto('/');
      await loginAndAwaitDashboard(page);

      // Verify dashboard cards are loading
      const linkCard = page.getByRole('heading', { name: 'Link Status', exact: true });

      await expect(linkCard).toBeVisible({ timeout: 5000 });
    });

    test('should persist authentication across a fresh page load', async ({ page }) => {
      // Login and land on the dashboard.
      await page.goto('/');
      await loginAndAwaitDashboard(page);

      const context = page.context();
      await page.close();
      const restoredPage = await context.newPage();
      await restoredPage.goto('/', { waitUntil: 'domcontentloaded' });
      await expect(restoredPage.getByTestId('page-header-title')).toBeVisible({ timeout: 20000 });

      // Should NOT show login form
      const loginForm = restoredPage.getByLabel(/username/i);
      await expect(loginForm).not.toBeVisible();
    });
  });

  test.describe('Mobile Logout', () => {
    test('should logout successfully on mobile viewport', async ({ page }) => {
      // Set mobile viewport
      await page.setViewportSize({ width: 375, height: 667 });

      // Login and land on the dashboard.
      await page.goto('/');
      await loginAndAwaitDashboard(page);

      // The account menu is in the rail, and at phone width the rail is
      // behind the menu button (owner 2026-09-15: one bar at phone width, the
      // profile/interface/theme controls fold into the drawer). Open it first.
      await page.getByTestId('mobile-menu-toggle').click();
      // `:visible` because both rails are in the document — the phone drawer
      // and the `hidden lg:flex` desktop rail — and only one is on screen.
      // PR-1.2: explicit visibility settle (see Logout Flow describe).
      const logoutButton = page.locator('[data-testid="rail-sign-out"]:visible');
      await expect(logoutButton).toBeVisible({ timeout: 5000 });

      await logoutButton.click();

      // Verify redirect to login
      await expect(page.getByTestId('login-title')).toBeVisible({
        timeout: 5000,
      });
    });
  });

  test.describe('Token Refresh', () => {
    // The browser drops the access cookie when it expires after 15 minutes;
    // the refresh cookie carries the session for its 24 hours (#4407).
    test('a reload after the access cookie expired stays signed in', async ({ page, context }) => {
      await page.goto('/');
      await loginAndAwaitDashboard(page);

      await context.clearCookies({ name: 'seed_access' });
      await page.reload();

      // Either page may renew it: a poll on the old one can be first, and its
      // answer must survive the reload.
      await expect(page.getByTestId('page-header-title')).toBeVisible();
      await expect(page.getByTestId('login-title')).toHaveCount(0);
      const cookies = await context.cookies();
      expect(cookies.map((cookie) => cookie.name)).toContain('seed_access');
    });

    // A browser restoring its tabs: both find the access cookie gone, and the
    // refresh token works for only one of them.
    test('two tabs reloaded together after the access cookie expired stay signed in', async ({
      page,
      context,
    }) => {
      await page.goto('/');
      await loginAndAwaitDashboard(page);
      const second = await context.newPage();
      await second.goto('/');
      await expect(second.getByTestId('page-header-title')).toBeVisible();

      await context.clearCookies({ name: 'seed_access' });
      await Promise.all([page.reload(), second.reload()]);

      for (const tab of [page, second]) {
        await expect(tab.getByTestId('page-header-title')).toBeVisible();
        await expect(tab.getByTestId('login-title')).toHaveCount(0);
      }
    });

    test('a tab goes on after another tab renewed the session', async ({ page, context }) => {
      await page.goto('/');
      await loginAndAwaitDashboard(page);
      const second = await context.newPage();
      // Each tab saves once, so each holds the CSRF token of the session.
      for (const tab of [page, second]) {
        await tab.goto('/dashboard');
        await saveDashboard(tab);
      }

      // One tab renews the session for both, and the other still holds the old
      // session's token. Either may be first, as both pages poll.
      await context.clearCookies({ name: 'seed_access' });
      for (const tab of [second, page]) {
        await saveDashboard(tab);
      }
    });

    test('two tabs that save at the same moment after the session lapsed both do', async ({
      page,
      context,
    }) => {
      await page.goto('/');
      await loginAndAwaitDashboard(page);
      const tabs = [page, await context.newPage()];
      for (const tab of tabs) {
        await tab.goto('/dashboard');
        await saveDashboard(tab);
      }

      // Neither save leaves until both tabs have sent one, so both find the
      // session lapsed, and both then need the new session's CSRF token.
      const held: (() => void)[] = [];
      await context.route('**/users/me/dashboard', async (route) => {
        if (route.request().method() === 'PUT' && held.length < tabs.length) {
          await new Promise<void>((go) => {
            held.push(go);
            if (held.length === tabs.length) for (const release of held) release();
          });
        }
        await route.continue();
      });
      await context.clearCookies({ name: 'seed_access' });
      await Promise.all(tabs.map(saveDashboard));
      for (const tab of tabs) await expect(tab.getByTestId('login-title')).toHaveCount(0);
    });

    test('a reload with neither cookie asks for a sign-in, without calling it an expiry', async ({
      page,
      context,
    }) => {
      await page.goto('/');
      await loginAndAwaitDashboard(page);

      await context.clearCookies();
      await page.reload();

      await expect(page.getByTestId('login-title')).toBeVisible();
      await expect(page.getByTestId('login-notice')).toHaveCount(0);
    });
  });
});
