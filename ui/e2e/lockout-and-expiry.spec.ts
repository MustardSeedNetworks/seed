import {
  type APIRequest,
  type APIRequestContext,
  type APIResponse,
  expect,
} from '@playwright/test';
import { TEST_CREDENTIALS } from './helpers/auth';
import { confirmedHeaders, type OwnDaemon, test } from './helpers/own-daemon';

/**
 * What the daemon does with repeated wrong passwords and with a session that
 * is no longer good. actionable-errors and auth-complete cover how the page
 * words these answers; here the daemon gives them.
 */

const PASSWORD = 'Seed-E2E-Locked-Passphrase-2026!'; // gitleaks:allow — test fixture, for the account this spec creates
const WRONG = 'not-the-password';
/** Failures that lock an account, and that pause an address. */
const LIMIT = 5;
const ACCESS_COOKIE = 'seed_access';

/** A signed-out client at an address no other test has used. */
async function newClient(requests: APIRequest, daemon: OwnDaemon): Promise<APIRequestContext> {
  return requests.newContext({
    baseURL: daemon.url,
    ignoreHTTPSErrors: true,
    storageState: { cookies: [], origins: [] },
    extraHTTPHeaders: { 'X-Forwarded-For': daemon.nextClientAddress() },
  });
}

async function signInAs(
  client: APIRequestContext,
  username: string,
  password: string,
): Promise<APIResponse> {
  return client.post('/api/v1/auth/login', { data: { username, password } });
}

// Signing in sets a fresh daemon up, so its accounts exist in every test.
test.beforeEach(async ({ page }) => {
  await page.goto('/');
  await expect(page.getByTestId('page-header-title')).toBeVisible();
});

test('wrong passwords lock the account from every address until an administrator resets it', async ({
  page,
  playwright,
  trial,
}) => {
  const username = `e2e-locked-${Date.now()}`;
  const created = await page.request.post('/api/v1/users', {
    headers: await confirmedHeaders(page.request),
    data: { username, password: PASSWORD, role: 'viewer' },
  });
  expect(created.ok(), await created.text()).toBe(true);

  // Each guess comes from an address of its own, so only the account can lock.
  let refusal = '';
  for (let guess = 0; guess < LIMIT; guess++) {
    const client = await newClient(playwright.request, trial.daemon);
    const response = await signInAs(client, username, WRONG);
    expect(response.status()).toBe(401);
    refusal = ((await response.json()) as { message: string }).message;
    await client.dispose();
  }

  const owner = await newClient(playwright.request, trial.daemon);
  try {
    // Refused like a wrong password, so the answer does not say the name exists.
    const locked = await signInAs(owner, username, PASSWORD);
    expect(locked.status()).toBe(401);
    expect(await locked.json()).toMatchObject({ message: refusal });
    // Only that account is locked.
    const admin = await signInAs(owner, TEST_CREDENTIALS.username, TEST_CREDENTIALS.password);
    expect(admin.status()).toBe(200);

    // Reactivating a deactivated account is what clears its lock.
    for (const isActive of [false, true]) {
      const saved = await page.request.patch(`/api/v1/users/${username}`, {
        headers: await confirmedHeaders(page.request),
        data: { isActive },
      });
      expect(saved.ok(), await saved.text()).toBe(true);
    }
    expect((await signInAs(owner, username, PASSWORD)).status()).toBe(200);
  } finally {
    await owner.dispose();
  }
});

test('wrong passwords pause the address they came from, whatever names it tried', async ({
  playwright,
  trial,
}) => {
  const guesser = await newClient(playwright.request, trial.daemon);
  const neighbour = await newClient(playwright.request, trial.daemon);
  try {
    for (let guess = 1; guess < LIMIT; guess++) {
      expect((await signInAs(guesser, `e2e-nobody-${guess}`, WRONG)).status()).toBe(401);
    }
    expect((await signInAs(guesser, 'e2e-nobody', WRONG)).status()).toBe(429);

    const { username, password } = TEST_CREDENTIALS;
    const paused = await signInAs(guesser, username, password);
    expect(paused.status()).toBe(429);
    expect(Number(paused.headers()['retry-after'])).toBeGreaterThan(0);
    expect((await signInAs(neighbour, username, password)).status()).toBe(200);
  } finally {
    await guesser.dispose();
    await neighbour.dispose();
  }
});

test('an expired access token is renewed, and a session that is over asks for a sign-in', async ({
  page,
  context,
  playwright,
  trial,
}) => {
  const accessCookie = async () =>
    (await context.cookies()).find((cookie) => cookie.name === ACCESS_COOKIE)?.value;

  const first = await accessCookie();
  expect(first).toBeTruthy();

  // The browser drops the access cookie when it expires; the refresh cookie
  // outlives it. Reloading here signs out instead of renewing: seed#4407.
  await context.clearCookies({ name: ACCESS_COOKIE });
  await page.getByTestId('sidebar-nav-polling-targets').filter({ visible: true }).click();
  await expect(page.getByTestId('target-add')).toBeEnabled();
  await expect.poll(async () => (await accessCookie()) ?? first).not.toBe(first);

  // The daemon signs sessions with a key it makes at every start, so a
  // restart ends them all.
  await trial.daemon.stop();
  await trial.daemon.start(playwright.request);
  await page.reload();
  await expect(page.getByTestId('login-title')).toBeVisible();
  expect((await page.request.get('/api/v1/users/me')).status()).toBe(401);
});
