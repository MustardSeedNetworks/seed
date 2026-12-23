import { skipSetupWizard } from '@mustardseednetworks/ui-shared/e2e/auth';
import { expect, type Page } from '@playwright/test';
import { test } from './fixtures';

/**
 * Windows inventory (P-D11, seed#3515).
 *
 * The suite daemon is unlicensed and has no Windows host to read, so the
 * licence and the reads are served from routes: a host waiting for its
 * certificate to be trusted, and one with an inventory.
 */

const PENDING = 'wmt-0000000000a1';
const READ = 'wmt-0000000000a2';

async function fulfil(page: Page, path: string, json: unknown): Promise<void> {
  await page.route(
    (url) => url.pathname === path,
    (route) => route.fulfill({ json }),
  );
}

async function licensedHosts(page: Page): Promise<void> {
  await fulfil(page, '/api/v1/license', {
    tier: 'Pro',
    tierValue: 2,
    isTrialMode: false,
    canMintTokens: true,
    activated: true,
    features: ['server_monitoring'],
  });
  const base = {
    port: 5986,
    credentialsId: 'cred-1',
    createdAt: '2026-12-20T10:00:00Z',
    updatedAt: '2026-12-20T10:00:00Z',
  };
  await fulfil(page, '/api/v1/wmi-targets', {
    count: 2,
    targets: [
      {
        ...base,
        id: PENDING,
        name: 'dc-01',
        host: '192.0.2.10',
        lastStatus: 'cert_unconfirmed',
        pendingCertSha256: 'AB'.repeat(32),
      },
      {
        ...base,
        id: READ,
        name: 'app-01',
        host: '192.0.2.11',
        lastStatus: 'ok',
        certSha256: 'CD'.repeat(32),
      },
    ],
  });
  await page.route(`**/api/v1/wmi-targets/${PENDING}/inventory`, (route) =>
    route.fulfill({
      status: 404,
      json: { error: { code: 'not_found', message: 'No inventory' } },
    }),
  );
  await fulfil(page, `/api/v1/wmi-targets/${READ}/inventory`, {
    targetId: READ,
    collectedAt: '2026-12-20T10:00:00Z',
    inventory: {
      os: {
        caption: 'Microsoft Windows Server 2025 Standard',
        version: '10.0.26100',
        buildNumber: '26100',
        architecture: '64-bit',
      },
      system: {
        manufacturer: 'Dell Inc.',
        model: 'PowerEdge R660',
        domain: 'example.com',
        memoryBytes: 68_719_476_736,
      },
      firmware: { serialNumber: 'EXAMPLE1', version: '2.3.5' },
      processors: [{ name: 'Intel Xeon Silver 4410Y', cores: 12, logicalCores: 24 }],
      disks: [{ deviceId: 'C:', sizeBytes: 480_000_000_000, freeBytes: 210_000_000_000 }],
      adapters: [
        {
          description: 'Intel Ethernet 10G 2P X710',
          macAddress: '00:00:5E:00:53:10',
          ipAddresses: ['192.0.2.11', '2001:db8::11'],
        },
      ],
      software: Array.from({ length: 14 }, (_, i) => ({
        name: `Program ${String(i + 1).padStart(2, '0')}`,
        version: `1.${i}`,
        vendor: 'Example Software',
      })),
    },
  });
}

for (const viewport of [
  { width: 1440, height: 900 },
  { width: 390, height: 844 },
]) {
  test(`an operator trusts a certificate and reads an inventory at ${viewport.width}px`, async ({
    page,
  }) => {
    await licensedHosts(page);
    let confirmed: unknown = null;
    await page.route(`**/api/v1/wmi-targets/${PENDING}/certificate`, (route) => {
      confirmed = route.request().postDataJSON();
      return route.fulfill({ status: 204 });
    });
    await page.setViewportSize(viewport);
    await skipSetupWizard(page);
    await page.goto('/windows-inventory');

    await expect(page.getByTestId('windows-cert-pending')).toHaveText('AB'.repeat(32));
    await page.getByTestId('windows-cert-confirm').click();
    await expect.poll(() => confirmed).toEqual({ fingerprint: 'AB'.repeat(32) });

    await page.getByTestId(`windows-host-${READ}`).click();
    const inventory = page.getByTestId('windows-inventory');
    await expect(inventory).toContainText('PowerEdge R660');
    await expect(inventory).toContainText('Program 01');

    const overflow = await page.evaluate(
      () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
    );
    expect(overflow).toBe(0);
  });
}
