import { mkdir } from 'node:fs/promises';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { AUTH_STORAGE_STATE } from '@mustardseednetworks/ui-shared/e2e/auth';
import { chromium, type FullConfig } from '@playwright/test';
import { signIn } from './helpers/sign-in';

// ESM equivalent of __dirname; Playwright executes this file as ESM so
// the CommonJS globals are not available.
const __filename = fileURLToPath(import.meta.url);
const __dirname = dirname(__filename);

/**
 * One real login at suite start, persisted to AUTH_STORAGE_STATE, which
 * playwright.config.ts names as every spec's storageState. It proves the
 * credentials (and completes first-run setup) before any spec runs;
 * e2e/fixtures.ts then swaps that path for a per-worker session, because
 * refresh tokens rotate and one login shared by every context would sign the
 * suite out at its first concurrent refresh. auth-complete.spec.ts
 * opts back into a clean unauthenticated context with
 * `test.use({ storageState: { cookies: [], origins: [] } })` so they
 * still exercise the real form.
 *
 * In CI the seed binary starts fresh each run, so there is no admin user
 * until signIn completes the first-run setup; see
 * helpers/sign-in.ts for why it all happens in a single browser context.
 */
async function globalSetup(config: FullConfig): Promise<void> {
  const [project] = config.projects;
  if (project === undefined) {
    throw new Error('global-setup: no Playwright project configured');
  }
  const baseURL = project.use.baseURL ?? process.env.E2E_BASE_URL ?? 'http://localhost:5173';
  const outPath = resolve(__dirname, '..', AUTH_STORAGE_STATE);

  await mkdir(dirname(outPath), { recursive: true });

  const browser = await chromium.launch();
  try {
    const context = await browser.newContext({
      baseURL,
      ignoreHTTPSErrors: true,
    });
    try {
      await signIn(context);
      await context.storageState({ path: outPath });
    } finally {
      await context.close();
    }
  } finally {
    await browser.close();
  }
}

export default globalSetup;
