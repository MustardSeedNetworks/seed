// What a person sees after the update, in a browser. Seed runs in the machine.
import { chromium } from 'playwright-core';

const browser = await chromium.launch({ channel: 'chrome' });
const context = await browser.newContext({ baseURL: 'https://localhost:8443', ignoreHTTPSErrors: true });
const answer = await context.request.post('/api/v1/auth/login', {
  data: { username: 'accept', password: process.env.PASSWORD },
});
if (!answer.ok()) throw new Error(`WRONG sign-in: ${answer.status()}`);
const page = await context.newPage();
await page.goto('/');
await page.getByTestId('rail-settings').filter({ visible: true }).waitFor({ timeout: 30000 });
await page.waitForLoadState('networkidle', { timeout: 15000 }).catch(() => {});
if ((await page.getByTestId('license-notice').count()) !== 0) {
  throw new Error('WRONG the page says that something is wrong with the license');
}
console.log('ok    the page opens, without a notice about the license');
await browser.close();
