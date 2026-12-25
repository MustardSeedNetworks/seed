import { expect, type Page } from '@playwright/test';
import { test } from './fixtures';

const BUNDLED = ['Manrope Variable', 'JetBrains Mono Variable'];

/**
 * A name that no bundled file has falls back to a system font without a word,
 * so this looks at the name every visible text asks for first, and at whether
 * the browser loaded it.
 */
async function expectBundledFonts(page: Page, where: string): Promise<void> {
  await page.evaluate(() => document.fonts.ready);
  const wrong = await page.evaluate((bundled) => {
    const plain = (name: string) => name.trim().replaceAll(/["']/g, '');
    const loaded = new Set(
      [...document.fonts].filter((f) => f.status === 'loaded').map((f) => plain(f.family)),
    );
    const found = new Set<string>();
    const texts = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
    while (texts.nextNode()) {
      const element = texts.currentNode.parentElement;
      const text = texts.currentNode.nodeValue?.trim();
      if (!(text && element?.checkVisibility())) continue;
      const family = plain(getComputedStyle(element).fontFamily.split(',')[0] ?? '');
      if (!(bundled.includes(family) && loaded.has(family)))
        found.add(`${family}: ${text.slice(0, 40)}`);
    }
    return [...found];
  }, BUNDLED);
  expect(wrong, where).toEqual([]);
}

test('every page in the menu uses the bundled fonts', async ({ page }) => {
  await page.goto('/');
  await expect(page.locator('h1').first()).toBeVisible();
  const paths = await page
    .locator('aside a[href^="/"]')
    .evaluateAll((links) => [...new Set(links.map((link) => link.getAttribute('href') ?? '/'))]);
  expect(paths.length).toBeGreaterThan(2);
  for (const path of paths) {
    await page.goto(path);
    await expect(page.locator('h1').first()).toBeVisible();
    await expectBundledFonts(page, path);
  }
});

test.describe('signed out', () => {
  test.use({ storageState: { cookies: [], origins: [] } });

  test('the sign-in page uses the bundled fonts', async ({ page }) => {
    await page.goto('/');
    await expect(page.locator('input[type="password"]').first()).toBeVisible();
    await expectBundledFonts(page, 'sign-in');
  });
});
