import { skipSetupWizard } from '@mustardseednetworks/ui-shared/e2e/auth';
import { expect, type Page } from '@playwright/test';
import { test } from './fixtures';
import { sidebarSettingsButton } from './helpers/auth';

/**
 * Cisco Meraki and Palo Alto in Settings (seed#3519), against the E2E daemon.
 * "No", the default, is saved and kept. "Yes" without an API key is refused
 * with the server's reason. Neither leaves the daemon able to call out.
 */

const VENDORS = ['meraki', 'paloalto'] as const;

async function openVendors(page: Page): Promise<void> {
  await page.goto('/');
  await sidebarSettingsButton(page).click();
  await page.getByRole('tab', { name: 'Account' }).click();
  await page.getByRole('button', { name: 'Vendor management APIs' }).click();
}

for (const vendor of VENDORS) {
  test(`${vendor}: "no" is kept, and "yes" without a key is refused`, async ({ page }) => {
    const id = `integration-${vendor}`;
    const save = async (): Promise<number> => {
      const put = page.waitForResponse(
        (r) => r.request().method() === 'PUT' && r.url().endsWith(`/api/v1/integrations/${vendor}`),
      );
      await page.getByTestId(`${id}-save`).click();
      return (await put).status();
    };
    await skipSetupWizard(page);

    await openVendors(page);
    await page.getByTestId(`${id}-off`).check();
    expect(await save(), 'saving "no"').toBe(200);

    await openVendors(page);
    await expect(page.getByTestId(`${id}-off`)).toBeChecked();
    await expect(page.getByTestId(`${id}-unanswered`)).toHaveCount(0);

    await page.getByTestId(`${id}-on`).check();
    expect(await save(), 'saving "yes" without a key').toBe(400);
    await expect(page.getByTestId(`${id}-error`)).toContainText('the API needs an API key');

    await openVendors(page);
    await expect(page.getByTestId(`${id}-off`)).toBeChecked();
  });
}
