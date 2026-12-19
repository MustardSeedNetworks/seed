import { skipSetupWizard } from '@mustardseednetworks/ui-shared/e2e/auth';
import { expect, type Page } from '@playwright/test';
import { test } from './fixtures';

/**
 * Discover & Trace shows the route each router hop holds toward the target
 * (D-SEED-11), read from that router's SNMP table. A test host has no routed
 * network, so the licence and the trace answer are fulfilled with the shapes
 * the Go handlers send (internal/api handlers_path.go).
 */

async function fulfil(page: Page, path: string, body: unknown): Promise<void> {
  await page.route(
    (url) => url.pathname === path,
    (route) => route.fulfill({ json: body }),
  );
}

const TRACE = {
  l3Path: {
    target: '10.51.0.9',
    targetIp: '10.51.0.9',
    protocol: 'icmp',
    completed: true,
    hops: [
      { ttl: 1, ip: '10.0.0.1', rtt: 1_000_000, state: 'reply' },
      {
        ttl: 2,
        ip: '10.255.0.1',
        rtt: 2_000_000,
        state: 'reply',
        route: {
          device: '10.255.0.1',
          destination: '10.51.0.0',
          prefix: 16,
          nextHop: '203.0.113.2',
          ifIndex: 2,
          interface: 'Gi0/2',
          type: 'remote',
          protocol: 'ospf',
        },
      },
      { ttl: 3, ip: '10.51.0.9', rtt: 3_000_000, state: 'reply' },
    ],
  },
};

for (const width of [1440, 390]) {
  test(`a trace shows the route a router hop holds at ${width} px`, async ({ page }) => {
    await page.setViewportSize({ width, height: 900 });
    await fulfil(page, '/api/v1/license', {
      tier: 'Pro',
      tierValue: 2,
      isTrialMode: false,
      canMintTokens: true,
      activated: true,
      features: ['path_analysis'],
    });
    await fulfil(page, '/api/v1/path/path', TRACE);
    await skipSetupWizard(page);
    await page.goto('/path');

    await page.getByRole('textbox', { name: 'Enter target' }).fill('10.51.0.9');
    await page.getByRole('button', { name: 'Trace', exact: true }).click();

    const hop = page.getByTestId('l3-hop-2');
    await expect(hop.getByTestId('l3-hop-route')).toContainText(
      'Route to 10.51.0.0/16 via 203.0.113.2',
    );
    await expect(hop.getByTestId('l3-hop-route')).toContainText('out Gi0/2');
    await expect(page.getByTestId('l3-hop-1').getByTestId('l3-hop-route')).toHaveCount(0);
    const box = await hop.boundingBox();
    expect((box?.x ?? 0) + (box?.width ?? 0)).toBeLessThanOrEqual(width);
  });
}
