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
const notice = page.getByTestId('license-notice');
await notice.waitFor({ timeout: 30000 }).catch(() => {
  throw new Error('WRONG the page has no notice about the license');
});
const text = (await notice.innerText()).replace(/\s+/g, ' ');
console.log(`      ${text}`);
if (!text.includes('Free') || !text.includes('its features are off') || !text.includes('license activate')) {
  throw new Error('WRONG the notice does not say what happened and what to do');
}
console.log('ok    the page says that the license is off, and how to get it back');
await browser.close();
