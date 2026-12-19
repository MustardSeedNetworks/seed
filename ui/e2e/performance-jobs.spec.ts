import { skipSetupWizard } from '@mustardseednetworks/ui-shared/e2e/auth';
import { expect } from '@playwright/test';
import { test } from './fixtures';

/**
 * The Performance card runs the speed test and the iperf3 client as jobs
 * (S6-3c). A test host has no internet speed server or iperf3 peer, so POST
 * /jobs answers the speedtest kind with a finished job and records every kind
 * submitted. The iperf3 test needs the binary and a server, so the install read
 * says iperf3 is present and the active profile names a server.
 */

const IPERF = {
  bandwidth: 941.2,
  transfer: 1121.6,
  retransmits: 0,
  jitter: 0,
  lostPackets: 0,
  lostPercent: 0,
  protocol: 'tcp',
  direction: 'upload',
  duration: 10,
  server: '10.0.0.9',
  port: 5201,
  timestamp: '2026-12-08T10:00:00Z',
};

const SPEEDTEST = {
  download: 412.5,
  upload: 38.2,
  latency: 9,
  server: 'Example ISP',
  location: 'Denver, CO',
  host: 'speed.example.net:8080',
  distance: 12.3,
  timestamp: '2026-12-08T10:00:00Z',
  testDuration: 30,
};

test('a run-all starts both tests as jobs and shows their results', async ({ page }) => {
  const kinds: string[] = [];
  await page.route(/\/api\/v1\/jobs(\?.*)?$/, (route) => {
    if (route.request().method() !== 'POST') {
      return route.fallback();
    }
    const body = route.request().postDataJSON() as { kind: string };
    kinds.push(body.kind);
    return route.fulfill({
      status: 201,
      json: {
        id: `${body.kind}-e2e`,
        kind: body.kind,
        state: 'succeeded',
        progress: 1,
        result: body.kind === 'speedtest' ? SPEEDTEST : IPERF,
      },
    });
  });
  await page.route('**/api/v1/iperf/info', (route) =>
    route.fulfill({ json: { installed: true, version: 'iperf 3.17' } }),
  );
  await page.route('**/api/v1/profiles/active', async (route) => {
    const response = await route.fetch();
    const profile = (await response.json()) as {
      config?: { settings?: Record<string, unknown> };
    };
    const settings = profile.config?.settings ?? {};
    // A profile's iperf block replaces the defaults whole, so the server is
    // added to the daemon's own defaults rather than to an empty block.
    const defaults = (await (await page.request.get('/api/v1/settings/defaults')).json()) as {
      iperf?: Record<string, unknown>;
      cardSettings?: { performance?: { iperf?: Record<string, unknown> } };
    };
    const iperf = (settings.iperf as Record<string, unknown> | undefined) ?? defaults.iperf ?? {};
    // The iperf3 test also has to be switched on for a run-all.
    const cards = (settings.cardSettings ?? defaults.cardSettings ?? {}) as {
      performance?: { iperf?: Record<string, unknown> };
    };
    const cardSettings = {
      ...cards,
      performance: {
        ...cards.performance,
        iperf: { ...cards.performance?.iperf, enabled: true, autoRunOnLink: true },
      },
    };
    await route.fulfill({
      response,
      json: {
        ...profile,
        config: {
          ...profile.config,
          settings: {
            ...settings,
            cardSettings,
            iperf: { ...iperf, server: '10.0.0.9', enableServer: false },
          },
        },
      },
    });
  });
  await skipSetupWizard(page);
  await page.goto('/performance');
  await expect(page.getByText('iperf 3.17')).toBeVisible();

  await page.getByTestId('fab-run-all-tests').click();
  await expect(page.getByText('Denver, CO')).toBeVisible({ timeout: 15000 });
  await expect(page.getByText('941.20 Mbps')).toBeVisible();
  expect([...kinds].sort((a, b) => a.localeCompare(b))).toEqual(['iperf', 'speedtest']);
  await expect(page.getByTestId('speedtest-running')).toHaveCount(0);
});

test('the card shows the last speed test on record before any run', async ({ page }) => {
  await page.route(
    (url) => url.pathname === '/api/v1/jobs/latest' && url.searchParams.get('kind') === 'speedtest',
    (route) =>
      route.fulfill({
        json: {
          job: {
            id: 'last',
            kind: 'speedtest',
            state: 'succeeded',
            progress: 1,
            result: SPEEDTEST,
          },
        },
      }),
  );
  await skipSetupWizard(page);
  await page.goto('/performance');
  await expect(page.getByText('Denver, CO')).toBeVisible();
});
