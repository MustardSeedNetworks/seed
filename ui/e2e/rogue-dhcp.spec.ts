import { createSocket } from 'node:dgram';
import { skipSetupWizard } from '@mustardseednetworks/ui-shared/e2e/auth';
import { test as base, expect, type Locator, type Page } from '@playwright/test';
import { test } from './fixtures';
import { sidebarSettingsButton } from './helpers/auth';
import { OwnDaemon } from './helpers/own-daemon';
import { signIn } from './helpers/sign-in';

/**
 * Rogue DHCP detection in Settings > Network & Discovery (D-SEED-411), against real
 * daemons on the loopback interface. The suite's daemon must be able to
 * capture (CAP_NET_RAW), as for packet-capture.spec.ts. It is shared, so the
 * first test ends with the detection off and no known servers.
 */

async function openRogueDhcp(page: Page): Promise<Locator> {
  await page.goto('/');
  await expect(page.getByTestId('page-header-title')).toBeVisible({ timeout: 10000 });
  await sidebarSettingsButton(page).click();
  await page.getByRole('tab', { name: 'Network & Discovery' }).click();
  const section = page.getByTestId('rogue-dhcp-settings-section');
  await section.getByRole('button', { name: 'Rogue DHCP Detection' }).click();
  await expect(section.getByLabel('Look for rogue DHCP servers')).toBeEnabled();
  return section;
}

/** A DHCP offer from `server` to 127.0.0.1, so it never leaves this computer. */
async function offer(server: string): Promise<void> {
  const packet = Buffer.alloc(251);
  packet.set([2, 1, 6]); // a reply, Ethernet, six-byte addresses
  packet.writeUInt32BE(0x63825363, 236);
  packet.set([53, 1, 2, 54, 4, ...server.split('.').map(Number), 255], 240);
  const socket = createSocket('udp4');
  await new Promise<void>((sent, failed) => {
    socket.send(packet, 68, '127.0.0.1', (error) => (error ? failed(error) : sent()));
  });
  socket.close();
}

test('an operator turns the detection on, sees what it finds and turns it off', async ({
  page,
}) => {
  // Two full loads of the Settings drawer, and the wait for the list.
  test.slow();
  await skipSetupWizard(page);
  // Found servers stay listed as long as the daemon runs: each run has its own.
  const server = `192.0.2.${1 + (Date.now() % 254)}`;
  let section = await openRogueDhcp(page);
  await expect(section.getByTestId('rogue-dhcp-state')).toHaveText('The detection is off.');

  await section.getByLabel('Look for rogue DHCP servers').check();
  // The other specs share this daemon's alerts.
  await section.getByLabel('Raise an alert when an unknown server offers an address').uncheck();
  await section.getByTestId('rogue-dhcp-save').click();
  await expect(section.getByTestId('rogue-dhcp-state')).toContainText('The detection runs on lo');

  await offer(server);
  const found = section.getByTestId('rogue-dhcp-found').getByRole('listitem');
  const row = found.filter({ hasText: `${server} (` });
  await expect(row).toContainText('not in your list', { timeout: 30_000 });
  await row
    .getByRole('button', {
      name: new RegExp(
        `^Add ${server.replaceAll('.', String.raw`\.`)} with .* to the known servers$`,
      ),
    })
    .click();
  await section.getByTestId('rogue-dhcp-save').click();
  await expect(row).toContainText('(in your list)');

  section = await openRogueDhcp(page);
  await expect(section.getByTestId('rogue-dhcp-state')).toContainText('The detection runs on lo');
  await section.getByRole('button', { name: `Remove DHCP server ${server}` }).click();
  await section.getByLabel('Look for rogue DHCP servers').uncheck();
  await section.getByTestId('rogue-dhcp-save').click();
  await expect(section.getByTestId('rogue-dhcp-state')).toHaveText('The detection is off.');
  await expect(section.getByTestId('rogue-dhcp-known')).toHaveCount(0);
});

base(
  'the page says why the detection does not run on an interface nobody approved',
  async ({ browser, playwright }) => {
    base.slow();
    const daemon = await OwnDaemon.create();
    try {
      await daemon.start(playwright.request, { SEED_E2E_APPROVE: 'none' });
      const context = await browser.newContext({
        baseURL: daemon.url,
        ignoreHTTPSErrors: true,
        storageState: { cookies: [], origins: [] },
      });
      await signIn(context);
      const page = await context.newPage();
      await skipSetupWizard(page);
      const section = await openRogueDhcp(page);
      await section.getByLabel('Look for rogue DHCP servers').check();
      await section.getByTestId('rogue-dhcp-save').click();
      await expect(section.getByTestId('rogue-dhcp-not-running')).toContainText(
        'no administrator has approved that interface',
      );
      await expect(section.getByTestId('rogue-dhcp-none-found')).toHaveCount(0);
      await expect(section.getByLabel('Look for rogue DHCP servers')).toBeChecked();
      await context.close();
    } finally {
      await daemon.remove();
    }
  },
);
