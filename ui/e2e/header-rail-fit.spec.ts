import { setLanguage } from '@mustardseednetworks/ui-shared/e2e/languageLayout';
import { expect, type Locator, type Page } from '@playwright/test';
import { test } from './fixtures';

/**
 * The page header and the rail footer fit their space, in English and Spanish.
 *
 * On a phone the header's button squeezed the title and description into half
 * the width, and "Seguridad" ran under the help icon. On a desktop the rail's
 * fifth icon sat on the rail's edge. Both layouts live in ui-shared; these
 * checks hold Seed to them in a browser, which jsdom cannot measure.
 */

const LANGUAGE_KEY = 'language';
const PAGES = ['security', 'autotest', 'polling-targets', 'ip-sla'];

async function box(locator: Locator) {
  const bounds = await locator.boundingBox();
  if (!bounds) throw new Error('element has no box');
  return bounds;
}

async function openPage(page: Page, path: string): Promise<void> {
  await page.goto(`/${path}`);
  await expect(page.getByTestId('page-header-title')).toBeVisible();
}

for (const lang of ['en', 'es'] as const) {
  test.describe(`header and rail fit, ${lang}`, () => {
    test.beforeEach(async ({ page }) => {
      await setLanguage(page, LANGUAGE_KEY, lang);
    });

    for (const width of [390, 1280]) {
      test(`the page header keeps its title clear of the help icon at ${width}px`, async ({
        page,
      }) => {
        await page.setViewportSize({ width, height: 844 });
        for (const path of PAGES) {
          await openPage(page, path);
          const title = page.getByTestId('page-header-title');
          const help = await box(page.getByTestId('page-header-help-button'));
          const bounds = await box(title);
          const textFits = await title.evaluate((el) => el.scrollWidth <= el.clientWidth);
          expect(textFits, `${path}: title text overflows its box`).toBe(true);
          expect(bounds.x + bounds.width, `${path}: title runs under help`).toBeLessThanOrEqual(
            help.x,
          );
        }
      });
    }

    test('the run button stacks under the title and description at 390px', async ({ page }) => {
      await page.setViewportSize({ width: 390, height: 844 });
      for (const path of PAGES) {
        await openPage(page, path);
        const header = await box(page.getByTestId('page-header'));
        const description = await box(page.getByTestId('page-header-description'));
        const run = await box(page.getByTestId('page-header').getByTestId('fab-run-all-tests'));
        expect(run.y, `${path}: button is beside the text`).toBeGreaterThanOrEqual(
          description.y + description.height,
        );
        expect(description.width, `${path}: description is squeezed`).toBeGreaterThan(
          header.width * 0.9,
        );
      }
    });

    test('the five rail icons share the rail equally at 1280px', async ({ page }) => {
      await page.route('**/api/v1/fleet/siblings', (route) =>
        route.fulfill({
          json: {
            siblings: [{ product: 'stem', displayName: 'Stem', port: 8444, version: 'v1.0.0' }],
          },
        }),
      );
      await page.setViewportSize({ width: 1280, height: 844 });
      await openPage(page, 'security');
      // The rail draws what an earlier page load heard, so that no button moves.
      await expect
        .poll(() => page.evaluate(() => localStorage.getItem('msn-fleet-siblings')))
        .toContain('stem');
      await page.reload();
      const rail = page.getByTestId('sidebar-desktop');
      const ids = ['rail-apps', 'rail-help', 'rail-settings', 'rail-theme', 'rail-sign-out'];
      await expect(rail.getByTestId('rail-apps')).toBeVisible();
      const icons = await Promise.all(ids.map((id) => box(rail.getByTestId(id))));

      // Inside the rail, with the same space on both sides.
      const footer = await box(rail.getByTestId('rail-footer'));
      const [first, last] = [icons[0], icons[icons.length - 1]];
      const before = (first?.x ?? 0) - footer.x;
      const after = footer.x + footer.width - ((last?.x ?? 0) + (last?.width ?? 0));
      expect(before).toBeGreaterThan(0);
      expect(Math.abs(before - after)).toBeLessThanOrEqual(1);
      for (const icon of icons) expect(icon.width).toBeGreaterThanOrEqual(40);

      const steps = icons.slice(1).map((icon, i) => icon.x - (icons[i]?.x ?? 0));
      expect(Math.max(...steps) - Math.min(...steps)).toBeLessThanOrEqual(1);
    });
  });
}
