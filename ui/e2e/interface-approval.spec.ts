import { AUTH_STORAGE_STATE } from '@mustardseednetworks/ui-shared/e2e/auth';
import { expect, type Page } from '@playwright/test';
import { test } from './fixtures';
import { TEST_CREDENTIALS } from './helpers/auth';

/**
 * Interface approval (D-SEED-128). The suite daemon approves every host
 * interface (scripts/e2e-approve-interfaces.sh), so this spec reports the
 * selected one as unapproved until the browser has sent its approval.
 * Everything the approval sends is real: the step-up, the approval route and
 * the daemon's answer ("present", since the file already holds it). The spec
 * chooses the interface already selected, so the shared daemon's selection
 * does not move under the other specs.
 */

test.use({ storageState: AUTH_STORAGE_STATE });

const NEEDS_APPROVAL = 'needs administrator approval';

interface InterfaceList {
  currentInterface: string;
  ethernet: { name: string; approved: boolean }[];
}

/** Reports `target` unapproved until the approval route answers 200. */
async function hideApproval(
  page: Page,
): Promise<{ target: () => string; approvals: () => number }> {
  let target = '';
  let approvals = 0;
  await page.route('**/api/v1/interfaces', async (route) => {
    const response = await route.fetch();
    const list = (await response.json()) as InterfaceList;
    target = list.currentInterface;
    await route.fulfill({
      response,
      json: {
        ...list,
        ethernet: list.ethernet.map((iface) =>
          iface.name === target ? { ...iface, approved: approvals > 0 } : iface,
        ),
      },
    });
  });
  await page.route('**/api/v1/interfaces/approvals', async (route) => {
    const response = await route.fetch();
    if (response.ok()) {
      approvals += 1;
    }
    await route.fulfill({ response });
  });
  return { target: () => target, approvals: () => approvals };
}

/** Opens the interface menu once the shell has read the interface list. */
async function openInterfaceMenu(page: Page) {
  const listed = page.waitForResponse(
    (response) => new URL(response.url()).pathname === '/api/v1/interfaces',
  );
  await page.goto('/link');
  await listed;
  await page.locator('[data-testid="rail-product-slot"]:visible').click();
  return page.getByTestId('rail-product-slot-menu');
}

test.describe('interface approval', () => {
  test('an administrator approves an interface with the password, once', async ({ page }) => {
    const approval = await hideApproval(page);
    const menu = await openInterfaceMenu(page);
    expect(approval.target(), 'the daemon reported no current interface').not.toBe('');
    const option = menu.getByRole('menuitemradio', { name: new RegExp(approval.target()) });
    await expect(option).toContainText(NEEDS_APPROVAL);

    await option.click();
    const dialog = page.getByTestId('step-up-dialog');
    await expect(dialog).toBeVisible();
    await dialog.getByTestId('step-up-password').fill(TEST_CREDENTIALS.password);
    await dialog.getByTestId('step-up-confirm').click();
    await expect(dialog).toBeHidden();

    await expect.poll(approval.approvals).toBe(1);
    const reopened = await openInterfaceMenu(page);
    await expect(
      reopened.getByRole('menuitemradio', { name: new RegExp(approval.target()) }),
    ).not.toContainText(NEEDS_APPROVAL);
  });

  test('cancelling the password approves nothing and says why', async ({ page }) => {
    const approval = await hideApproval(page);
    const menu = await openInterfaceMenu(page);
    await menu.getByRole('menuitemradio', { name: new RegExp(approval.target()) }).click();

    const dialog = page.getByTestId('step-up-dialog');
    await dialog.getByTestId('step-up-cancel').click();
    await expect(dialog).toBeHidden();
    await expect(page.getByTestId('interface-action-error')).toBeVisible();
    expect(approval.approvals()).toBe(0);
  });
});
