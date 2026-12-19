import type { SetupCompleteRequest, SetupStatus } from '@mustardseednetworks/auth-ui/firstrun';
import { disableAnimations } from '@mustardseednetworks/ui-shared/e2e/auth';
import { expect, test } from '@playwright/test';
import { TEST_CREDENTIALS } from './helpers/auth';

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

test('setup takes the code from the host file, then signs in', async ({ page }) => {
  await disableAnimations(page);
  await page.route(/\/api\/v1\/setup\/status$/, (route) =>
    route.fulfill({
      json: {
        needsSetup: true,
        defaultUsername: TEST_CREDENTIALS.username,
        setupCodeStep: { file: CODE_FILE, command: CODE_COMMAND, shell: 'posix' },
        expiresAt: new Date(Date.now() + 15 * 60_000).toISOString(),
      } satisfies SetupStatus,
    }),
  );
  const posted: SetupCompleteRequest[] = [];
  await page.route(/\/api\/v1\/setup\/complete$/, async (route) => {
    const body = route.request().postDataJSON() as SetupCompleteRequest;
    posted.push(body);
    if (body.code !== CODE) {
      await route.fulfill({
        status: 403,
        json: {
          error:
            'Invalid setup code. Run the command this page shows again and copy the code it prints.',
        },
      });
      return;
    }
    if (body.password !== TEST_CREDENTIALS.password) {
      await route.fulfill({
        status: 400,
        json: {
          error: 'This password is too easy to guess. Use a longer passphrase of unrelated words.',
          reason: 'weak',
          score: 1,
        },
      });
      return;
    }
    await route.fulfill({ json: { status: 'success' } });
  });

  // The EoX question reads as unanswered on a fresh install.
  await page.route(/\/api\/v1\/lifecycle\/feed$/, (route) =>
    route.request().method() === 'GET'
      ? route.fulfill({
          json: {
            choice: 'unanswered',
            endpoint: '',
            tokenUrl: '',
            clientId: '',
            hasClientSecret: false,
            fetched: 0,
          },
        })
      : route.continue(),
  );

  await page.goto('/');
  // The exact command and where to run it, not just the path.
  await expect(page.getByTestId('setup-code-step-command')).toHaveText(CODE_COMMAND);
  await expect(page.getByTestId('setup-code-step-shell')).toContainText('in a terminal');
  await expect(page.getByTestId('setup-code-step-copy')).toBeVisible();
  await expect(page.getByTestId('setup-code-expires')).toContainText('This code expires at');
  await expect(page.getByTestId('setup-username')).toHaveValue(TEST_CREDENTIALS.username);

  const submit = async (code: string, password: string, username = 'netops'): Promise<void> => {
    await page.getByTestId('setup-token').fill(code);
    await page.getByTestId('setup-username').fill(username);
    await page.getByTestId('setup-password').fill(password);
    await page.getByTestId('setup-confirm-password').fill(password);
    await page.getByTestId('setup-submit').click();
  };

  // A name the server would refuse never leaves the page.
  await submit(CODE, TEST_CREDENTIALS.password, 'net ops');
  await expect(page.getByText('Username cannot contain spaces')).toBeVisible();

  await submit('WRONG-WRONG-WRONG-WRONG', TEST_CREDENTIALS.password);
  await expect(page.getByTestId('setup-action-error')).toContainText('Invalid setup code');

  await submit(CODE, 'Password1234!');
  await expect(page.getByTestId('setup-action-error')).toContainText('too easy to guess');

  await submit(CODE, TEST_CREDENTIALS.password, TEST_CREDENTIALS.username);
  await page.getByRole('button', { name: 'Skip for now' }).click();
  await expect(page.getByTestId('setup-eox-step')).toBeVisible();

  expect(posted.map((p) => [p.username, p.code])).toEqual([
    ['netops', 'WRONG-WRONG-WRONG-WRONG'],
    ['netops', CODE],
    [TEST_CREDENTIALS.username, CODE],
  ]);
});
