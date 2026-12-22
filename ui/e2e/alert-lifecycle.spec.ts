import { createSocket } from 'node:dgram';
import { type APIRequestContext, expect } from '@playwright/test';
import { test } from './helpers/own-daemon';

/**
 * An alert from the event that raises it to its resolution: a device logs an
 * error to Seed's syslog listener, the built-in rule raises an alert, and the
 * administrator acknowledges then resolves it. Both survive a reload.
 */

interface Alert {
  id: number;
  message: string;
  acknowledged: boolean;
  acknowledgedBy?: string;
  resolved: boolean;
}

// local0.error, the lowest severity the built-in syslog rule alerts on.
const PRIORITY = 16 * 8 + 3;

async function sendSyslog(port: number, message: string): Promise<void> {
  const socket = createSocket('udp4');
  const line = `<${PRIORITY}>1 ${new Date().toISOString()} e2e-switch e2e - - - ${message}`;
  await new Promise<void>((resolve, reject) => {
    socket.send(line, port, '127.0.0.1', (error) => (error ? reject(error) : resolve()));
  });
  socket.close();
}

async function alertFor(request: APIRequestContext, message: string): Promise<Alert | undefined> {
  const response = await request.get('/api/v1/alerts');
  expect(response.status()).toBe(200);
  const { alerts } = (await response.json()) as { alerts: Alert[] };
  return alerts.find((alert) => alert.message.includes(message));
}

test('a syslog error raises an alert that is acknowledged, then resolved', async ({
  page,
  trial,
}) => {
  test.slow();
  const message = `power supply 2 failed ${Date.now()}`;
  await sendSyslog(trial.daemon.syslogPort, message);
  await expect
    .poll(async () => (await alertFor(page.request, message)) !== undefined, {
      message: 'an alert for the logged error',
      timeout: 60_000,
    })
    .toBe(true);
  const raised = await alertFor(page.request, message);
  expect(raised).toMatchObject({ acknowledged: false, resolved: false });

  const row = page.getByTestId(`alert-row-${raised?.id}`);
  await page.goto('/alerts');
  await row.click();
  await page.getByTestId('alert-acknowledge').click();
  await expect(page.getByTestId('alert-acknowledge')).toHaveCount(0);
  await expect(page.getByTestId('alert-resolve')).toBeVisible();
  expect(await alertFor(page.request, message)).toMatchObject({
    acknowledged: true,
    acknowledgedBy: 'admin',
    resolved: false,
  });

  await page.reload();
  await row.click();
  await expect(page.getByTestId('alert-acknowledge')).toHaveCount(0);
  await page.getByTestId('alert-resolve').click();
  await expect(page.getByTestId('alert-resolve')).toHaveCount(0);
  expect(await alertFor(page.request, message)).toMatchObject({
    acknowledged: true,
    resolved: true,
  });
});
