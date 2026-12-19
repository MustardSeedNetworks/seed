import { skipSetupWizard } from '@mustardseednetworks/ui-shared/e2e/auth';
import { expect, type Page } from '@playwright/test';
import type { FlowConversationResponse } from '../src/types/generated/flow-conversation-response';
import { test } from './fixtures';

/**
 * Flow explorer (UI-SEED-23): the top talkers, conversations and applications
 * over a window.
 *
 * The empty and clamped states run against the real daemon, which the suite
 * starts unlicensed and with no flow collector bound. The populated lists are
 * mocked: filling them needs a Pro collector and an exporter. The drilldown
 * reads one conversation from the real daemon (which has no flows) and from a
 * mock that has some.
 */

const WINDOW = {
  from: '2026-10-06T00:00:00Z',
  to: '2026-10-07T00:00:00Z',
  days: 1,
  resolution: 'hourly',
  source: 'raw',
  clamped: false,
  requestedDays: 1,
};

test('a window with no flows says so, and a window past the licence is named', async ({ page }) => {
  await skipSetupWizard(page);
  await page.goto('/flows');
  await expect(page.getByTestId('flows-empty')).toBeVisible({ timeout: 10000 });
  await expect(page.getByTestId('flows-clamped')).toBeHidden();

  const reread = page.waitForResponse(
    (r) => r.url().includes('/api/v1/flows/top-talkers?range=90d&by=packets') && r.ok(),
  );
  await page.getByTestId('flows-rank').selectOption('packets');
  await page.getByTestId('flows-range').selectOption('90d');
  await reread;
  await expect(page.getByTestId('flows-clamped')).toBeVisible();
  await expect(page.getByTestId('flows-empty')).toBeVisible();
});

test('lists the top talkers, conversations and applications', async ({ page }) => {
  const seen: string[] = [];
  await page.route('**/api/v1/flows/top-*', (route) => {
    const url = new URL(route.request().url());
    seen.push(`${url.pathname}?${url.searchParams.toString()}`);
    const by = url.searchParams.get('by');
    const body: Record<string, unknown> = { window: WINDOW, by };
    if (url.pathname.endsWith('top-talkers')) {
      body.talkers = [
        { addr: '10.20.0.15', bytes: 734_003_200, packets: 512_000 },
        { addr: '2001:db8:20::42', bytes: 52_428_800, packets: 40_960 },
      ];
    } else if (url.pathname.endsWith('top-conversations')) {
      body.conversations = [
        {
          addrA: '10.20.0.15',
          addrB: '198.51.100.7',
          protocol: 6,
          bytes: 734_003_200,
          packets: 512_000,
        },
      ];
    } else {
      body.applications = [
        { name: 'https', bytes: 734_003_200, packets: 512_000 },
        { name: 'unknown', bytes: 1_048_576, packets: 900 },
      ];
    }
    return route.fulfill({ json: body });
  });
  await skipSetupWizard(page);
  await page.goto('/flows');

  const talkers = page.getByTestId('flows-talkers').locator('tbody tr');
  const conversations = page.getByTestId('flows-conversations').locator('tbody tr');
  const applications = page.getByTestId('flows-applications').locator('tbody tr');
  await expect(talkers).toHaveCount(2, { timeout: 10000 });
  await expect(talkers.first()).toContainText('10.20.0.15');
  await expect(conversations).toContainText('10.20.0.15');
  await expect(conversations).toContainText('198.51.100.7');
  await expect(conversations).toContainText('TCP');
  await expect(applications.last()).toContainText('Unidentified');

  seen.length = 0;
  await page.getByTestId('flows-range').selectOption('7d');
  await expect.poll(() => seen.length).toBe(3);
  expect(seen.every((q) => q.endsWith('?range=7d&by=bytes'))).toBe(true);
});

const CONVERSATION = {
  addrA: '10.20.0.15',
  addrB: '2001:db8:20::42',
  protocol: 6,
  bytes: 734_003_200,
  packets: 512_000,
};
const CONVERSATION_ROW = `flows-conversations-row-${CONVERSATION.addrA}|${CONVERSATION.addrB}|6`;

/** Serves the three top-N lists with one conversation in them. */
async function mockTops(page: Page): Promise<void> {
  await page.route('**/api/v1/flows/top-*', (route) => {
    const url = new URL(route.request().url());
    const body: Record<string, unknown> = { window: WINDOW, by: url.searchParams.get('by') };
    if (url.pathname.endsWith('top-conversations')) {
      body.conversations = [CONVERSATION];
    } else if (url.pathname.endsWith('top-talkers')) {
      body.talkers = [{ addr: CONVERSATION.addrA, bytes: 734_003_200, packets: 512_000 }];
    } else {
      body.applications = [{ name: 'https', bytes: 734_003_200, packets: 512_000 }];
    }
    return route.fulfill({ json: body });
  });
}

test('a conversation drills into its traffic each way and its flows', async ({ page }) => {
  await mockTops(page);
  const detail: FlowConversationResponse = {
    window: WINDOW,
    addrA: CONVERSATION.addrA,
    addrB: CONVERSATION.addrB,
    protocol: 6,
    aToB: { flows: 1, bytes: 2_000_000, packets: 1_500 },
    bToA: { flows: 2, bytes: 732_003_200, packets: 510_500 },
    flows: [
      {
        id: 41,
        start: '2026-10-06T23:58:00Z',
        end: '2026-10-06T23:59:00Z',
        srcAddr: CONVERSATION.addrB,
        srcPort: 443,
        dstAddr: CONVERSATION.addrA,
        dstPort: 51000,
        tcpFlags: 0x18,
        bytes: 732_003_200,
        packets: 510_500,
        application: 'https',
        exporter: '192.0.2.254',
      },
    ],
  };
  let asked = '';
  await page.route('**/api/v1/flows/conversation?*', (route) => {
    asked = new URL(route.request().url()).search;
    return route.fulfill({ json: detail });
  });
  await skipSetupWizard(page);
  await page.goto('/flows');

  await expect(page.getByTestId('flow-conversation-prompt')).toBeVisible({ timeout: 10000 });
  await page.getByTestId(CONVERSATION_ROW).click();
  await expect(page.getByTestId(CONVERSATION_ROW)).toHaveAttribute('aria-selected', 'true');

  const pane = page.getByTestId('flow-conversation');
  await expect(pane).toContainText(`${CONVERSATION.addrA} ↔ ${CONVERSATION.addrB}`);
  expect(new URLSearchParams(asked).get('b')).toBe(CONVERSATION.addrB);
  await expect(page.getByTestId('flow-conversation-a-to-b')).toContainText('1 flow');
  await expect(page.getByTestId('flow-conversation-b-to-a')).toContainText('2 flows');
  await expect(page.getByTestId('flow-conversation-shown')).toContainText('newest 1 of 3');
  const rows = page.getByTestId('flow-conversation-flows').locator('tbody tr');
  await expect(rows).toHaveCount(1);
  await expect(rows.first()).toContainText(`[${CONVERSATION.addrB}]:443`);
  await expect(rows.first()).toContainText('PSH ACK');
});

test('the drilldown reads the real daemon and says how far back flows go', async ({ page }) => {
  await mockTops(page);
  await skipSetupWizard(page);
  await page.goto('/flows');
  await page.getByTestId('flows-range').selectOption('30d');

  const read = page.waitForResponse(
    (r) => r.url().includes('/api/v1/flows/conversation?') && r.ok(),
  );
  await page.getByTestId(CONVERSATION_ROW).click();
  await read;
  await expect(page.getByTestId('flow-conversation-clamped')).toBeVisible();
  await expect(page.getByTestId('flow-conversation-none')).toBeVisible();
});
