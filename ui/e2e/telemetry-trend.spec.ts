import { skipSetupWizard } from '@mustardseednetworks/ui-shared/e2e/auth';
import { expect, type Page } from '@playwright/test';
import { test } from './fixtures';

/**
 * The 24-hour trend under the Gateway, DNS and Link cards (#325).
 *
 * A test host has sampled for minutes, not hours, so the history is mocked
 * with a day in which the gateway lost packets and the link dropped in one
 * hour. The live card endpoints are left alone: the trend reads its own
 * route, and the cards render it whatever the live values are.
 */

const HOURS = 24;
const FLAP_HOUR = 17;

function telemetryHistory(): unknown {
  const to = new Date();
  const points = Array.from({ length: HOURS }, (_, i) => ({
    bucket: new Date(to.getTime() - (HOURS - i) * 3_600_000).toISOString(),
    gatewayLatencyMs: i === FLAP_HOUR ? 40 : 2,
    gatewayLossPct: i === FLAP_HOUR ? 25 : 0,
    dnsQueryMs: 20,
    linkSamples: 60,
    linkDownSamples: i === FLAP_HOUR ? 3 : 0,
  }));
  return { interface: 'eth0', from: points[0]?.bucket, to: to.toISOString(), points };
}

async function mockHistory(page: Page): Promise<void> {
  await page.route('**/api/v1/history/telemetry', (route) =>
    route.fulfill({ json: telemetryHistory() }),
  );
}

const MOCK_GATEWAY = {
  gateway: '192.168.1.1',
  reachable: true,
  sent: 10,
  received: 10,
  lossPercent: 0,
  minTime: 1.2,
  maxTime: 3.4,
  avgTime: 2.1,
  lastTime: 2.0,
  status: 'success',
};

for (const width of [1440, 390]) {
  test.describe(`at ${width} px`, () => {
    test.beforeEach(async ({ page }) => {
      await page.setViewportSize({ width, height: 900 });
      await mockHistory(page);
      // CI has no active interface, so the live gateway card would sit in its
      // "no gateway" branch; the trend belongs to the populated one.
      await page.route(/\/api\/v1\/telemetry\/gateway(\?.*)?$/, (route) =>
        route.fulfill({ json: MOCK_GATEWAY }),
      );
      await skipSetupWizard(page);
    });

    test('the gateway trend states the day in text and names the worst hour', async ({ page }) => {
      await page.goto('/network');
      const summary = page.getByTestId('gateway-trend-summary');
      await expect(summary).toBeVisible({ timeout: 10000 });
      await expect(summary).toContainText('worst hour 40ms');
      await expect(page.getByTestId('gateway-trend-loss')).toContainText('25%');
      const box = await page.getByTestId('gateway-trend').boundingBox();
      expect(box?.width ?? 0).toBeLessThanOrEqual(width);
    });

    test('the link trend marks the hour the link went down', async ({ page }) => {
      await page.goto('/link');
      await expect(page.getByTestId('link-trend')).toBeVisible({ timeout: 10000 });
      await expect(page.getByTestId('link-trend-down-hour')).toHaveCount(1);
      await expect(page.getByTestId('link-trend-up-hour')).toHaveCount(HOURS - 1);
      await expect(page.getByTestId('link-trend-summary')).toContainText('1 of 24');
    });
  });
}

test('a fresh install says the trend is collecting rather than drawing nothing', async ({
  page,
}) => {
  await page.route('**/api/v1/history/telemetry', (route) =>
    route.fulfill({
      json: {
        interface: 'eth0',
        from: new Date().toISOString(),
        to: new Date().toISOString(),
        points: [],
      },
    }),
  );
  await skipSetupWizard(page);
  await page.goto('/link');
  await expect(page.getByTestId('link-trend-collecting')).toBeVisible({ timeout: 10000 });
});
