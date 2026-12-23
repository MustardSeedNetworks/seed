import { skipSetupWizard } from '@mustardseednetworks/ui-shared/e2e/auth';
import { expect } from '@playwright/test';
import { test } from './fixtures';

/**
 * IP SLA (UI-SEED-48): the page reads the daemon's real operations route. A
 * test host polls no Cisco target, so it lists none. The page's rendering of
 * operations and trends is covered in IpSlaPage.test.tsx.
 */
test('the daemon lists no operation and the page says so', async ({ page }) => {
  await skipSetupWizard(page);
  const list = page.waitForResponse((r) => r.url().endsWith('/api/v1/ip-sla/operations'));
  await page.goto('/ip-sla');
  expect((await list).status(), 'GET /api/v1/ip-sla/operations').toBe(200);
  await expect(page.getByTestId('ipsla-counts')).toHaveText('0 operations', { timeout: 10000 });
  await expect(page.getByText(/No IP SLA operation yet/)).toBeVisible();
});
