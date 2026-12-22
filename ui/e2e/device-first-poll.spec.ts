import { type APIRequestContext, expect } from '@playwright/test';
import { test } from './helpers/own-daemon';

/**
 * A device added by hand, from its credential to the topology map: the
 * scheduler makes the first poll with nobody pressing "Test target", and the
 * poll puts the device on the map under the name it gave itself.
 */

// The topology reconcilers run on a 30 s tick.
const RECONCILE_MS = 60_000;

async function nodeNamed(request: APIRequestContext, sysName: string): Promise<string> {
  const response = await request.get('/api/v1/topology/nodes');
  expect(response.status()).toBe(200);
  const { nodes } = (await response.json()) as { nodes?: { id: string; sysName?: string }[] };
  return nodes?.find((node) => node.sysName === sysName)?.id ?? '';
}

test('a device added with its credential is polled and appears on the map', async ({
  page,
  trial,
}) => {
  test.setTimeout(120_000);
  const { agent } = trial;
  const stamp = Date.now();
  const credential = `e2e-credential-${stamp}`;
  const device = `e2e-device-${stamp}`;
  agent.sysName = `e2e-sysname-${stamp}`;

  await page.goto('/polling-targets');
  await page.getByTestId('credentials-manage').click();
  await page.getByTestId('credential-add').click();
  await page.getByTestId('credential-name').fill(credential);
  await page.getByTestId('credential-community').fill(agent.community);
  await page.getByTestId('credential-save').click();
  await expect(page.getByTestId('credential-list')).toContainText(credential);
  await page.getByRole('button', { name: 'Close' }).last().click();

  await page.getByTestId('target-add').click();
  const form = page.getByRole('dialog', { name: 'Add device' });
  await form.getByTestId('target-name').fill(device);
  await form.getByTestId('target-ip').fill('127.0.0.1');
  await form.getByTestId('target-credential').selectOption({ label: credential });
  await form.getByRole('checkbox').check();
  await form.getByTestId('target-save').click();
  await expect(form).toBeHidden();

  const row = page.getByTestId(/^target-row-/).filter({ hasText: device });
  await expect(async () => {
    await page.reload();
    await row.click();
    await expect(page.getByTestId('target-last-status').getByRole('definition')).toHaveText('ok', {
      timeout: 2_000,
    });
  }).toPass({ timeout: 45_000 });
  await expect(page.getByTestId('target-last-success')).not.toContainText('Never');

  await expect
    .poll(() => nodeNamed(page.request, agent.sysName), {
      message: 'the polled device is a topology node',
      timeout: RECONCILE_MS,
    })
    .not.toBe('');
  const node = await nodeNamed(page.request, agent.sysName);
  await page.goto('/topology');
  await expect(page.getByTestId(`topology-graph-node-${node}`)).toBeVisible();

  await page.goto('/polling-targets');
  await row.click();
  await page.getByTestId('target-delete').click();
  await page.getByRole('dialog').getByRole('button', { name: 'Delete' }).click();
  await expect(row).toHaveCount(0);
});
