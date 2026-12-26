import { readFile, writeFile } from 'node:fs/promises';
import { resolve } from 'node:path';
import { AUTH_STORAGE_STATE } from '@mustardseednetworks/ui-shared/e2e/auth';
import { type Browser, type BrowserContext, test as base } from '@playwright/test';
import { signIn } from './helpers/sign-in';

/**
 * Each worker signs in once and carries its own session from test to test.
 *
 * Refresh tokens rotate: each works once, and presenting a rotated one ends the
 * whole session. When every context started from the one global-setup login,
 * the first test to refresh (an access token lives 15 minutes) rotated the
 * shared refresh token, and the next context to refresh presented the old one
 * and signed the suite out. A worker runs one test at a time, so its session is
 * refreshed by one context at a time, and the session cookies each test leaves
 * behind, rotated tokens included, are what the next test in that worker starts
 * from. Nothing else carries over: local storage and any other cookie stay as
 * the sign-in left them, so a test cannot leak a role or a route into the next.
 *
 * Specs that override storageState (an unauthenticated context) are left alone.
 * A spec that names the suite session itself, test.use({ storageState:
 * AUTH_STORAGE_STATE }), replaces the storageState fixture below with that
 * value, so its context opens on the global-setup login, which a restart of the
 * daemon ends; the context fixture swaps the worker's session cookies in.
 */
const SIGNED_IN = resolve(AUTH_STORAGE_STATE);

function isSuiteSession(storageState: unknown): boolean {
  return typeof storageState === 'string' && resolve(storageState) === SIGNED_IN;
}

const SESSION_COOKIES = new Set(['seed_access', 'seed_refresh']);

type StoredState = Awaited<ReturnType<BrowserContext['storageState']>>;
type SignInOptions = Pick<
  Parameters<Browser['newContext']>[0] & object,
  'baseURL' | 'ignoreHTTPSErrors' | 'extraHTTPHeaders'
>;

/**
 * Sign in from a context of its own. The options carry the worker's
 * X-Forwarded-For (playwright.config.ts), so the password hash is charged to
 * the worker's address like the rest of its traffic.
 */
async function signInWorker(browser: Browser, options: SignInOptions, path: string): Promise<void> {
  const context = await browser.newContext(options);
  try {
    await signIn(context);
    await context.storageState({ path });
  } finally {
    await context.close();
  }
}

/**
 * Write the context's session cookies into the worker's state file, leaving the
 * rest of the file as the sign-in wrote it. Reports false when the test ended
 * the session, so the caller signs in again.
 */
async function carrySession(context: BrowserContext, path: string): Promise<boolean> {
  const live = (await context.cookies()).filter((c) => SESSION_COOKIES.has(c.name));
  if (!live.some((c) => c.name === 'seed_refresh' && c.value !== '')) {
    return false;
  }
  const state = JSON.parse(await readFile(path, 'utf8')) as StoredState;
  state.cookies = [...state.cookies.filter((c) => !SESSION_COOKIES.has(c.name)), ...live];
  await writeFile(path, JSON.stringify(state, null, 2));
  return true;
}

/** How many tests this worker has run, for the address of the next one. */
let clients = 0;

export const test = base.extend<object, { workerSession: string }>({
  workerSession: [
    async ({ browser }, use, workerInfo) => {
      const path = resolve(`playwright/.auth/worker-${workerInfo.parallelIndex}.json`);
      const { baseURL, ignoreHTTPSErrors, extraHTTPHeaders } = workerInfo.project.use;
      await signInWorker(browser, { baseURL, ignoreHTTPSErrors, extraHTTPHeaders }, path);
      await use(path);
    },
    { scope: 'worker' },
  ],

  // Every test is a client of its own. The daemon limits some routes to five
  // requests per client per minute, POST /jobs among them, so tests that shared
  // the worker's address also shared that limit, and one of them could be refused
  // for what the tests before it had sent.
  extraHTTPHeaders: async ({ extraHTTPHeaders }, use, testInfo) => {
    clients += 1;
    await use({
      ...extraHTTPHeaders,
      'X-Forwarded-For': `198.19.${testInfo.workerIndex & 0xff}.${clients & 0xff}`,
    });
  },

  storageState: async ({ storageState, workerSession }, use) => {
    await use(isSuiteSession(storageState) ? workerSession : storageState);
  },

  context: async (
    { context, storageState, workerSession, browser, baseURL, ignoreHTTPSErrors, extraHTTPHeaders },
    use,
  ) => {
    const named = isSuiteSession(storageState);
    if (named) {
      const worker = JSON.parse(await readFile(workerSession, 'utf8')) as StoredState;
      await context.addCookies(worker.cookies.filter((c) => SESSION_COOKIES.has(c.name)));
    }
    await use(context);
    if (storageState !== workerSession && !named) {
      return;
    }
    // Carry the session forward, or sign in again when the test ended it.
    if (await carrySession(context, workerSession)) {
      return;
    }
    await signInWorker(browser, { baseURL, ignoreHTTPSErrors, extraHTTPHeaders }, workerSession);
  },
});
