import { skipSetupWizard } from '@mustardseednetworks/ui-shared/e2e/auth';
import { expect, type Page } from '@playwright/test';
import { test } from './fixtures';

/**
 * AutoTest page (seed#4132), against the E2E daemon.
 *
 * The first test reads the record list from the real API. The others route
 * the job submission and the record list to fixed runs, because what a real
 * run finds depends on the runner's network: one with a failing DHCP stage,
 * then a re-test of the same jack that passes.
 */

const JACK = 'B2-104';

function stages(dhcp: 'pass' | 'fail') {
  return [
    {
      stage: 'link',
      outcome: 'pass',
      reason: 'ok',
      durationMs: 3,
      readings: [{ label: 'speed', value: '1000Mb/s' }],
    },
    dhcp === 'fail'
      ? { stage: 'dhcp', outcome: 'fail', reason: 'noAddress', durationMs: 4 }
      : {
          stage: 'dhcp',
          outcome: 'pass',
          reason: 'ok',
          durationMs: 4,
          readings: [{ label: 'address', value: '192.0.2.40' }],
        },
    { stage: 'gateway', outcome: 'pass', reason: 'ok', durationMs: 5 },
  ];
}

const FAILING = {
  id: '6f1c1d3e-0000-4000-8000-000000000001',
  interface: 'eth0',
  jackLabel: JACK,
  verdict: 'fail',
  startedAt: '2026-12-14T10:00:00Z',
  durationMs: 12,
  stages: stages('fail'),
};

const FIXED = {
  ...FAILING,
  id: '6f1c1d3e-0000-4000-8000-000000000002',
  previousId: FAILING.id,
  verdict: 'pass',
  startedAt: '2026-12-14T11:00:00Z',
  stages: stages('pass'),
};

/** A run on a Wi-Fi interface held by a weaker access point of its network. */
const STICKY = {
  ...FAILING,
  id: '6f1c1d3e-0000-4000-8000-000000000003',
  interface: 'wlan0',
  verdict: 'warn',
  stages: [
    {
      stage: 'wifi',
      outcome: 'warn',
      reason: 'strongerBss',
      durationMs: 3600,
      readings: [
        { label: 'ssid', value: 'corp' },
        { label: 'signal', value: '-68 dBm' },
      ],
    },
  ],
};

/** Routes the record list and the job submission; each run returns the next report. */
async function routeRuns(page: Page, runs: (typeof FAILING)[]): Promise<{ bodies: unknown[] }> {
  const kept: (typeof FAILING)[] = [];
  const bodies: unknown[] = [];
  await page.route('**/api/v1/autotest/results', (route) =>
    route.fulfill({ json: { count: kept.length, results: [...kept].reverse() } }),
  );
  await page.route('**/api/v1/jobs', async (route) => {
    if (route.request().method() !== 'POST') {
      await route.fallback();
      return;
    }
    bodies.push(route.request().postDataJSON());
    const next = runs[kept.length];
    if (!next) {
      throw new Error('more runs submitted than routed');
    }
    kept.push(next);
    await route.fulfill({
      status: 201,
      json: {
        id: `job-${kept.length}`,
        kind: 'autotest',
        state: 'succeeded',
        progress: 1,
        result: next,
      },
    });
  });
  return { bodies };
}

test.describe('AutoTest', () => {
  test.beforeEach(async ({ page }) => {
    await skipSetupWizard(page);
  });

  test('the daemon serves the record list and the page opens on it', async ({ page }) => {
    const list = page.waitForResponse((r) => r.url().endsWith('/api/v1/autotest/results'));
    await page.goto('/autotest');
    expect((await list).status(), 'GET /api/v1/autotest/results').toBe(200);
    await expect(page.getByTestId('autotest-rollup')).toBeVisible();
    await expect(page.getByTestId('autotest-run')).toBeVisible();
  });

  test('a run shows the verdict and a stage opens its fix in help', async ({ page }) => {
    const { bodies } = await routeRuns(page, [FAILING]);
    await page.goto('/autotest');
    await page.getByTestId('autotest-jack').fill(JACK);
    await page.getByTestId('autotest-run').click();

    const rollup = page.getByTestId('autotest-rollup');
    await expect(rollup.locator('[data-state="crit"]')).toBeVisible();
    await expect(rollup.getByRole('heading')).toHaveText('DHCP failed: No lease and no address');
    expect(bodies).toEqual([{ kind: 'autotest', params: { jackLabel: JACK } }]);

    await page.getByTestId('autotest-fix-dhcp').click();
    const drawer = page.getByTestId('help-drawer');
    await expect(drawer).toBeVisible();
    await expect(drawer.getByRole('heading', { name: 'DHCP', exact: true })).toBeVisible();
  });

  test('a Wi-Fi finding names the stronger access point and opens Wi-Fi help', async ({ page }) => {
    await routeRuns(page, [STICKY]);
    await page.goto('/autotest');
    await page.getByTestId('autotest-jack').fill(JACK);
    await page.getByTestId('autotest-run').click();

    const stage = page.getByTestId('autotest-stage-wifi');
    await expect(stage).toHaveAttribute('data-outcome', 'warn');
    await expect(stage).toContainText('A stronger access point of this network is in reach');
    await expect(stage).toContainText('Network (SSID)');

    await page.getByTestId('autotest-fix-wifi').click();
    const drawer = page.getByTestId('help-drawer');
    await expect(drawer).toBeVisible();
    await expect(drawer.getByText('Stronger access point in reach')).toBeVisible();
  });

  test('a re-test of the same jack shows each stage before and after', async ({ page }) => {
    const { bodies } = await routeRuns(page, [FAILING, FIXED]);
    await page.goto('/autotest');
    await page.getByTestId('autotest-jack').fill(JACK);
    await page.getByTestId('autotest-run').click();
    await expect(page.getByTestId('autotest-stage-dhcp')).toHaveAttribute('data-outcome', 'fail');

    await page.getByTestId('autotest-retest').click();
    await expect(page.getByTestId('autotest-stage-dhcp')).toHaveAttribute('data-outcome', 'pass');
    await expect(page.getByTestId('autotest-before-dhcp')).toContainText('Fail');
    await expect(page.getByTestId('autotest-compared')).toBeVisible();
    await expect(page.getByTestId('autotest-rollup').locator('[data-state="ok"]')).toBeVisible();
    expect(bodies[1]).toEqual({ kind: 'autotest', params: { jackLabel: JACK } });
  });
});
