import { skipSetupWizard } from '@mustardseednetworks/ui-shared/e2e/auth';
import { expect, type Page } from '@playwright/test';
import { test } from './fixtures';

/**
 * The device-problems card on the Topology page (S6-3): what the SNMP rules
 * found on polled devices and what Seed found on the wire. A test host polls
 * no devices and its daemon runs unlicensed, so the licence and both anomaly
 * lists are fulfilled with the shapes the Go handlers send.
 */

async function fulfil(page: Page, path: string, body: unknown): Promise<void> {
  await page.route(
    (url) => url.pathname === path,
    (route) => route.fulfill({ json: body }),
  );
}

const FCS = {
  defKey: 'snmp-fcs-errors',
  category: 'nethealth',
  severity: 'warning',
  subject: { kind: 'interface', id: 'target-1/Gi0/3' },
  title: 'FCS errors on an Ethernet port',
  description: 'The port received frames whose frame check sequence did not match.',
  impact: 'The device on the far end of this cable loses packets in bursts.',
  recommendation:
    'Swap the patch cable on this port first. Fixed when the FCS counter stops climbing across two polls.',
  evidence: {
    finding: 'Gi0/3: 120 FCS errors a minute, threshold 10.',
    device: 'access-sw-2',
    target: 'target-1',
    value: '120/min',
    threshold: '10/min',
  },
  firstSeen: '2026-12-08T10:00:00Z',
  lastSeen: '2026-12-08T10:05:00Z',
  count: 2,
};

const DUPLICATE_IP = {
  defKey: 'wired-duplicate-ip',
  category: 'nethealth',
  severity: 'critical',
  subject: { kind: 'address', id: '10.0.0.5' },
  title: 'Duplicate IP address',
  description:
    "More than one hardware address answered discovery's ARP probe for one IPv4 address.",
  impact: 'Neighbours send traffic for the address to whichever device answered last.',
  recommendation:
    'Search the Network Discovery list on the Security page for each hardware address in the finding. Clears when the next discovery sweep hears one hardware address for the address.',
  evidence: {
    finding:
      '10.0.0.5 is answered by 2 hardware addresses (02:00:00:00:00:01, 02:00:00:00:00:02); one owner is expected.',
    target: '10.0.0.5',
    macs: '02:00:00:00:00:01,02:00:00:00:00:02',
    value: '2',
    threshold: '1',
  },
  firstSeen: '2026-12-08T10:00:00Z',
  lastSeen: '2026-12-08T10:00:00Z',
  count: 1,
};

for (const width of [1440, 390]) {
  test(`a Pro operator reads what was measured and what to do at ${width} px`, async ({ page }) => {
    await page.setViewportSize({ width, height: 900 });
    await fulfil(page, '/api/v1/license', {
      tier: 'Pro',
      tierValue: 2,
      isTrialMode: false,
      canMintTokens: true,
      activated: true,
      features: ['anomaly_detection'],
    });
    await fulfil(page, '/api/v1/telemetry/snmp/anomalies', {
      timestamp: '2026-12-08T10:05:00Z',
      anomalies: [FCS],
      activeCount: 1,
    });
    await fulfil(page, '/api/v1/telemetry/wired/anomalies', {
      timestamp: '2026-12-08T10:05:00Z',
      anomalies: [DUPLICATE_IP],
      activeCount: 1,
    });
    await skipSetupWizard(page);
    await page.goto('/topology');

    const card = page.getByTestId('device-anomalies-card');
    await expect(card.getByTestId('device-anomaly-finding')).toHaveText([
      DUPLICATE_IP.evidence.finding,
      'Gi0/3: 120 FCS errors a minute, threshold 10.',
    ]);
    await expect(card.getByTestId('device-anomaly-recommendation').last()).toContainText(
      'Fixed when',
    );
    await expect(card.getByText('access-sw-2')).toBeVisible();
    const box = await card.boundingBox();
    expect(box?.width ?? 0).toBeLessThanOrEqual(width);
  });
}

test('the card does not render without the anomaly feature', async ({ page }) => {
  await skipSetupWizard(page);
  await page.goto('/topology');
  await expect(page.getByTestId('page-header-title')).toBeVisible();
  await expect(page.getByTestId('device-anomalies-card')).toHaveCount(0);
});
