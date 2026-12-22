import { expect, type Page } from '@playwright/test';
import { test } from './fixtures';

/**
 * On a touch screen every button, select and tab answers a tap over 44px of
 * height. The height is probed, not read from the box: a small icon button
 * keeps its size and takes the rest through an invisible hit area.
 */
const PAGES = ['dashboard', 'link', 'security', 'autotest', 'path', 'alerts', 'polling-targets'];

/** 2px of a control's 44 may go to the hit area of a neighbour 8px away. */
const MIN_TAP_HEIGHT = 42;

test.use({ viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true });

function shortTargets(page: Page, minimum: number): Promise<string[]> {
  return page.evaluate((min) => {
    const short: string[] = [];
    for (const el of document.querySelectorAll<HTMLElement>(
      'header button, main button, main select, main [role="tab"], main a[data-variant]',
    )) {
      el.scrollIntoView({ block: 'center' });
      const box = el.getBoundingClientRect();
      if (box.width === 0 || getComputedStyle(el).visibility === 'hidden') continue;
      const x = box.left + box.width / 2;
      const middle = box.top + box.height / 2;
      const answers = (y: number): boolean => {
        const hit = document.elementFromPoint(x, y);
        return hit !== null && el.contains(hit);
      };
      if (!answers(middle)) continue;
      let top = middle;
      let bottom = middle;
      while (middle - top < min && answers(top - 1)) top -= 1;
      while (bottom - middle < min && answers(bottom + 1)) bottom += 1;
      const height = bottom - top + 1;
      if (height < min) {
        const name = el.dataset.testid ?? el.getAttribute('aria-label') ?? el.textContent?.trim();
        short.push(`${name}: ${Math.round(height)}px`);
      }
    }
    return short;
  }, minimum);
}

for (const path of PAGES) {
  test(`every control on /${path} is easy to tap`, async ({ page }) => {
    await page.goto(`/${path}`);
    await expect(page.getByTestId('page-header-title')).toBeVisible();
    await expect.poll(() => shortTargets(page, MIN_TAP_HEIGHT)).toEqual([]);
  });
}
