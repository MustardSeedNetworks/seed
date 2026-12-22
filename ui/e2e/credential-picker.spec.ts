import { skipSetupWizard } from '@mustardseednetworks/ui-shared/e2e/auth';
import { expect, type Page } from '@playwright/test';
import { test } from './fixtures';

/**
 * The SNMP credential vault through the UI (seed#2523, seed#1799): add a v2c
 * credential, see the device form's picker offer it, re-key it, delete it.
 *
 * The first test runs against the shared CI daemon and saves no device: a free
 * licence allows one polling target and other specs take it in parallel
 * workers (see mib-browser.spec.ts). The second needs an SNMP agent that
 * answers, so it runs under scripts/e2e-niac-link.sh, which starts NIAC over a
 * veth pair and a Pro trial: it adds a device through the picker, polls it,
 * and sees the vault refuse to delete a credential a device still uses.
 */

const agentIPs = (process.env.SEED_E2E_SNMP_IPS ?? '').split(',').filter(Boolean);
const community = process.env.SEED_E2E_SNMP_COMMUNITY ?? '';
const withAgent = process.env.SEED_E2E_NIAC_LINK === '1' && agentIPs.length > 0 && community !== '';

function credentialRow(page: Page, name: string) {
  return page.getByTestId('credential-list').getByRole('listitem').filter({ hasText: name });
}

async function addCredential(page: Page, name: string, secret: string): Promise<void> {
  await page.getByTestId('credentials-manage').click();
  await page.getByTestId('credential-add').click();
  await page.getByTestId('credential-name').fill(name);
  await page.getByTestId('credential-community').fill(secret);
  await page.getByTestId('credential-save').click();
  await expect(credentialRow(page, name)).toBeVisible();
}

async function deleteCredential(page: Page, name: string) {
  await credentialRow(page, name).getByTestId('credential-delete').click();
  const confirm = page.getByRole('dialog', { name: `Delete credential "${name}"?` });
  await confirm.getByRole('button', { name: 'Delete' }).click();
  return confirm;
}

test.beforeEach(async ({ page }) => {
  await skipSetupWizard(page);
  await page.goto('/polling-targets');
  await expect(page.getByTestId('target-add')).toBeEnabled({ timeout: 10_000 });
});

test('a credential added here is offered by the device picker, then re-keyed and removed', async ({
  page,
}) => {
  const name = `e2e-cred-${Date.now()}`;
  await addCredential(page, name, 'e2e-community');
  await page.getByRole('button', { name: 'Close' }).last().click();

  await page.getByTestId('target-add').click();
  const form = page.getByRole('dialog', { name: 'Add device' });
  await expect(form.getByTestId('target-credential')).toBeEnabled();
  await expect(form.getByTestId('target-credential').getByRole('option', { name })).toHaveCount(1);
  await form.getByRole('button', { name: 'Cancel' }).click();

  await page.getByTestId('credentials-manage').click();
  await credentialRow(page, name).getByTestId('credential-edit').click();
  await expect(page.getByTestId('credential-kind')).toBeDisabled();
  await page.getByTestId('credential-community').fill('e2e-rotated');
  await page.getByTestId('credential-save').click();
  await expect(credentialRow(page, name)).toBeVisible();

  const confirm = await deleteCredential(page, name);
  await expect(confirm).toBeHidden();
  await expect(credentialRow(page, name)).toHaveCount(0);
});

test.describe('with an SNMP agent', () => {
  test.skip(!withAgent, 'needs scripts/e2e-niac-link.sh (a NIAC SNMP agent over a veth pair)');
  test.setTimeout(120_000);

  test('a v2c device added through the picker polls, and holds its credential', async ({
    page,
  }) => {
    const stamp = Date.now();
    const credential = `e2e-picker-${stamp}`;
    const device = `e2e-picker-device-${stamp}`;
    await addCredential(page, credential, community);
    await page.getByRole('button', { name: 'Close' }).last().click();

    await page.getByTestId('target-add').click();
    const form = page.getByRole('dialog', { name: 'Add device' });
    await form.getByTestId('target-name').fill(device);
    await form.getByTestId('target-ip').fill(agentIPs[0] ?? '');
    await form.getByTestId('target-credential').selectOption({ label: credential });
    await form.getByRole('checkbox').check();
    await form.getByTestId('target-save').click();
    await expect(form).toBeHidden();

    const row = page.locator('[data-testid^="target-row-"]').filter({ hasText: device });
    await row.click();
    await page.getByTestId('target-test').click();
    await expect(page.getByTestId('target-last-status').getByRole('definition')).toHaveText('ok', {
      timeout: 60_000,
    });

    // The vault refuses to strand a device: the server's reason and next step.
    await page.getByTestId('credentials-manage').click();
    const refused = await deleteCredential(page, credential);
    await expect(refused.getByTestId('credential-delete-error')).toContainText('still referenced');
    await refused.getByRole('button', { name: 'Cancel' }).click();
    await page.getByRole('button', { name: 'Close' }).last().click();

    await page.getByTestId('target-delete').click();
    await page.getByRole('dialog').getByRole('button', { name: 'Delete' }).click();
    await expect(row).toHaveCount(0);

    await page.getByTestId('credentials-manage').click();
    await deleteCredential(page, credential);
    await expect(credentialRow(page, credential)).toHaveCount(0);
  });
});
