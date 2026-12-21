import type { SetupCompleteRequest } from '@mustardseednetworks/auth-ui/firstrun';
import { disableAnimations } from '@mustardseednetworks/ui-shared/e2e/auth';
import { expect, test } from '@playwright/test';
import { TEST_CREDENTIALS } from './helpers/auth';
import { claimThroughWizard, servePendingSetup } from './helpers/setup-wizard';

/**
 * First run with the setup code (AUTHB-SEED), against the E2E daemon.
 *
 * Global setup already claimed the shared daemon through the real setup code
 * (helpers/sign-in.ts reads the file the daemon names and posts it), so this
 * spec stands in for a fresh install with two routes: setup status says setup
 * is needed, offers the configured admin name and carries the host command
 * that reads the code, and setup completion answers the way the daemon does
 * for a wrong code, a weak password and a good pair. The sign-in that follows
 * is the daemon's own, so the last submission names the account global setup
 * created.
 */

const CODE_FILE = '/var/lib/seed/setup/setup-code';
const CODE_COMMAND = `sudo -u seed cat ${CODE_FILE}`;
const CODE = 'ABCDE-FGHJK-LMNPQ-RSTUV';

test.use({ storageState: { cookies: [], origins: [] } });

test('setup takes the code from the host file and the update choice, then signs in', async ({
  page,
}) => {
  await disableAnimations(page);
  await servePendingSetup(page, {
    needsSetup: true,
    defaultUsername: TEST_CREDENTIALS.username,
    setupCodeStep: { file: CODE_FILE, command: CODE_COMMAND, shell: 'posix' },
    expiresAt: new Date(Date.now() + 15 * 60_000).toISOString(),
    defaultUpdates: 'on',
  });
  const posted: SetupCompleteRequest[] = [];
  await page.route(/\/api\/v1\/setup\/complete$/, async (route) => {
    const body = route.request().postDataJSON() as SetupCompleteRequest;
    posted.push(body);
    if (body.code !== CODE) {
      await route.fulfill({
        status: 403,
        json: {
          code: 'permission_denied',
          message: 'The setup code does not match.',
          hint: 'Run the command this page shows again and copy the code it prints.',
        },
      });
      return;
    }
    if (body.password !== TEST_CREDENTIALS.password) {
      await route.fulfill({
        status: 400,
        json: {
          code: 'invalid_input',
          message: 'This password is too easy to guess.',
          hint: 'Use a longer passphrase of unrelated words.',
          field: 'password',
        },
      });
      return;
    }
    await route.fulfill({ json: { status: 'success' } });
  });

  await page.goto('/');
  // The exact command and where to run it, not just the path.
  await expect(page.getByTestId('setup-code-step')).toContainText(CODE_COMMAND);
  await expect(page.getByTestId('setup-code-step')).toContainText('in a terminal');
  await expect(page.getByText('This code expires at')).toBeVisible();
  await expect(page.getByTestId('setup-username')).toHaveValue(TEST_CREDENTIALS.username);

  // A refused code stays beside the update choice with the server's reason.
  await claimThroughWizard(page, { code: 'WRONG-WRONG-WRONG-WRONG', updates: 'on' });
  await expect(page.getByTestId('setup-step-error')).toContainText('does not match');

  // A refused password returns to the account step, on that field.
  await page.getByTestId('setup-updates-back').click();
  await claimThroughWizard(page, { code: CODE, password: 'Password1234!', updates: 'on' });
  await expect(page.getByText('This password is too easy to guess.')).toBeVisible();
  await expect(page.getByTestId('setup-password')).toBeVisible();

  await claimThroughWizard(page, { code: CODE, updates: 'off' });
  await expect(page.getByTestId('setup-secure-skip')).toBeVisible();

  expect(posted.map((p) => [p.code, p.updates])).toEqual([
    ['WRONG-WRONG-WRONG-WRONG', 'on'],
    [CODE, 'on'],
    [CODE, 'off'],
  ]);
});
