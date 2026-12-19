import {
  expectNoClippedText,
  expectNoHorizontalScroll,
  setLanguage,
} from '@mustardseednetworks/ui-shared/e2e/languageLayout';
import { test } from './fixtures';

/**
 * Language layout sanity (ES overflow detection)
 *
 * Spanish UI strings run ~30% longer than English on average. The
 * unit tests / key-resolution tests / language-switch spec only
 * verify that ES text RENDERS — they don't catch when text
 * overflows containers sized for shorter EN text.
 *
 * This spec exercises a small fixed set of high-traffic views in ES
 * and asserts that key text containers don't overflow their parents
 * (causing clipping, mid-word wrap, or horizontal scrollbars).
 *
 * Full pixel-diff visual regression is intentionally NOT in this
 * spec — see the cross-repo discussion in niac-go#733 for rationale.
 *
 * Mirrors niac-go#733 for cross-product coverage. Uses seed's bare
 * `language` localStorage key.
 */

const LOCAL_STORAGE_KEY = 'language';

test.describe('Language layout sanity', () => {
  for (const lang of ['en', 'es'] as const) {
    test.describe(`${lang.toUpperCase()} dashboard`, () => {
      test.beforeEach(async ({ page }) => {
        await setLanguage(page, LOCAL_STORAGE_KEY, lang);
        await page.goto('/');
        await page.waitForLoadState('domcontentloaded');
      });

      test('no horizontal scrollbar on dashboard', async ({ page }) => {
        await expectNoHorizontalScroll(page);
      });

      test("section headings don't get clipped", async ({ page }) => {
        // Section headings include "Connectivity" → "Conectividad",
        // "Network" → "Red", "Testing & Discovery" → "Pruebas y
        // descubrimiento" (~50% wider). High-risk because chrome is
        // sized for EN word count.
        await expectNoClippedText(page, 'h1, h2, h3');
      });
    });
  }
});
