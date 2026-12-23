import type { SetupStatus } from '@mustardseednetworks/auth-ui/firstrun';
import type { Page } from '@playwright/test';
import { TEST_CREDENTIALS } from './auth';

/**
 * The first-run specs stand in for a fresh install on the shared E2E daemon,
 * which global setup already claimed: they serve setup status from a route,
 * fill the shared wizard's account step, pick the update choice and claim.
 */

/** A pending setup that offers the suite's admin name. */
export const PENDING_SETUP = {
  needsSetup: true,
  defaultUsername: TEST_CREDENTIALS.username,
  setupCodeStep: { file: '/tmp/t', command: 'sudo cat /tmp/t', shell: 'posix' },
} satisfies SetupStatus;

export async function servePendingSetup(page: Page, status: SetupStatus = PENDING_SETUP) {
  // The page reads the status again when the wizard ends.
  let claimed = false;
  page.on('response', (response) => {
    claimed ||= response.url().endsWith('/api/v1/setup/complete') && response.ok();
  });
  await page.route(/\/api\/v1\/setup\/status$/, (route) =>
    route.fulfill({ json: claimed ? ({ needsSetup: false } satisfies SetupStatus) : status }),
  );
}

interface Claim {
  code: string;
  password?: string;
  username?: string;
  updates?: 'on' | 'off';
}

/** Fills the account step, continues, picks the update choice and claims. */
export async function claimThroughWizard(page: Page, claim: Claim): Promise<void> {
  await page.getByTestId('setup-token').fill(claim.code);
  await page.getByTestId('setup-username').fill(claim.username ?? TEST_CREDENTIALS.username);
  await page.getByTestId('setup-password').fill(claim.password ?? TEST_CREDENTIALS.password);
  await page.getByTestId('setup-account-continue').click();
  await page.getByTestId(claim.updates === 'on' ? 'setup-updates-on' : 'setup-updates-off').check();
  await page.getByTestId('setup-submit').click();
}

/** Skips the second factor; the readiness and product steps follow. */
export async function skipSecondFactor(page: Page): Promise<void> {
  await page.getByTestId('setup-secure-skip').click();
}
