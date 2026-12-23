import { expect } from '@playwright/test';
import { test } from './helpers/own-daemon';

/**
 * The live event stream is a Pro feature, so this runs on the trial daemon.
 *
 * The browser gives up on an event stream for good at any answer but 200, so
 * one 503 from a proxy left the shell disconnected until a reload (#4458).
 */
test('the shell reconnects by itself after the live stream is refused once', async ({ page }) => {
  let requests = 0;
  await page.route('**/api/v1/events', async (route) => {
    requests += 1;
    if (requests === 1) {
      // A stream that ends at once: the browser reconnects after `retry` ms.
      await route.fulfill({ contentType: 'text/event-stream', body: 'retry: 50\n\n' });
    } else if (requests === 2) {
      await route.fulfill({ status: 503 });
    } else {
      await route.continue();
    }
  });
  await page.goto('/link', { waitUntil: 'domcontentloaded' });

  const status = page.getByTestId('rail-status').filter({ visible: true });
  await expect(status).toContainText('Disconnected', { timeout: 20_000 });
  await expect(status).toContainText('Connected', { timeout: 15_000 });
  expect(requests).toBe(3);
});
