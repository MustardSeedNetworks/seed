import { expect } from '@playwright/test';
import { test as base, OwnDaemon } from './helpers/own-daemon';
import { SnmpAgent } from './helpers/snmp-agent';
import { SpeedtestServer } from './helpers/speedtest-server';

/**
 * The internet speed test, run by the daemon against a server on this machine:
 * a run that measures, one the server refuses, and one stopped midway.
 */

const test = base.extend<object, { standIn: SpeedtestServer }>({
  standIn: [
    async ({ playwright: _playwright }, use) => {
      const server = await SpeedtestServer.start();
      await use(server);
      await server.stop();
    },
    { scope: 'worker' },
  ],

  trial: [
    async ({ playwright, standIn }, use) => {
      const daemon = await OwnDaemon.create();
      try {
        await daemon.start(playwright.request, standIn.env);
        await use({ daemon, agent: new SnmpAgent() });
      } finally {
        await daemon.remove();
      }
    },
    { scope: 'worker', timeout: 60_000 },
  ],
});

test.skip(
  process.platform === 'darwin',
  'Go trusts only the system keychain on macOS, so the daemon refuses the stand-in certificate',
);

// Each direction is measured for up to 15 s.
test.setTimeout(120_000);
const RUN_MS = 60_000;

test('a speed test measures, and the card keeps its result', async ({ page, standIn }) => {
  standIn.refuse = false;
  await page.goto('/performance');
  await page.getByTestId('fab-run-all-tests').click();
  await expect(page.getByTestId('speedtest-phase')).toContainText('Testing download', {
    timeout: RUN_MS,
  });
  await expect(page.getByText('Stand-in, Loopback')).toBeVisible({ timeout: RUN_MS });
  await expect(page.getByTestId('speedtest-action-error')).toHaveCount(0);

  await page.reload();
  await expect(page.getByText('Stand-in, Loopback')).toBeVisible();
});

test('a refused speed test says so, and a retry can be stopped', async ({ page, standIn }) => {
  standIn.refuse = true;
  await page.goto('/performance');
  await page.getByTestId('fab-run-all-tests').click();
  const error = page.getByTestId('speedtest-action-error');
  await expect(error).toContainText('no data could be downloaded', { timeout: RUN_MS });

  standIn.refuse = false;
  await error.getByRole('button', { name: 'Try again' }).click();
  await expect(error).toHaveCount(0);
  await expect(page.getByTestId('speedtest-phase')).toContainText('Testing download', {
    timeout: RUN_MS,
  });
  await page.getByTestId('speedtest-stop').click();
  await expect(page.getByTestId('speedtest-running')).toHaveCount(0, { timeout: 5000 });
  await expect(error).toHaveCount(0);
  await expect(page.getByTestId('fab-run-all-tests')).toBeEnabled();
});
