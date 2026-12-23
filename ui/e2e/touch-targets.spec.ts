import { expect, type Page } from '@playwright/test';
import { test } from './fixtures';
import { sidebarSettingsButton } from './helpers/auth';

/**
 * On a touch screen every button, select and tab answers a tap over 44px of
 * height. The height is probed, not read from the box: a small icon button
 * keeps its size and takes the rest through an invisible hit area.
 */
const PAGES = ['dashboard', 'link', 'security', 'autotest', 'path', 'alerts', 'polling-targets'];

/** 2px of a control's 44 may go to the hit area of a neighbour 8px away. */
const MIN_TAP_HEIGHT = 42;

const CONTROLS = ['button', 'select', '[role="tab"]', 'a[data-variant]'];
const PAGE_CONTROLS = ['header button', ...CONTROLS.map((control) => `main ${control}`)].join();
const DIALOG_CONTROLS = CONTROLS.map((control) => `[role="dialog"] ${control}`).join();

/** The forms and lists that open over a page, by the button that opens them. */
const DIALOGS = [
  ['polling-targets', 'target-add'],
  ['polling-targets', 'credentials-manage'],
  ['polling-targets?tab=groups', 'group-add'],
  ['ipam', 'scope-add'],
  ['path', 'discovery-card-maximize'],
  ['logs', 'logs-card-maximize'],
] as const;

test.use({ viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true });

function shortTargets(page: Page, controls: string): Promise<string[]> {
  return page.evaluate(
    ([selector, min]) => {
      const short: string[] = [];
      for (const el of document.querySelectorAll<HTMLElement>(selector)) {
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
    },
    [controls, MIN_TAP_HEIGHT] as const,
  );
}

for (const path of PAGES) {
  test(`every control on /${path} is easy to tap`, async ({ page }) => {
    await page.goto(`/${path}`);
    await expect(page.getByTestId('page-header-title')).toBeVisible();
    await expect.poll(() => shortTargets(page, PAGE_CONTROLS)).toEqual([]);
  });
}

for (const [path, opener] of DIALOGS) {
  test(`every control in the ${opener} dialog is easy to tap`, async ({ page }) => {
    await page.goto(`/${path}`);
    await page.getByTestId(opener).click();
    await expect(page.getByRole('dialog')).toBeVisible();
    await expect.poll(() => shortTargets(page, DIALOG_CONTROLS)).toEqual([]);
  });
}

test('every control in settings is easy to tap', async ({ page }) => {
  test.slow();
  await page.goto('/link');
  await page.getByTestId('mobile-menu-toggle').click();
  await sidebarSettingsButton(page).click();
  const drawer = page.getByTestId('settings-drawer');
  await expect(drawer).toBeVisible();
  for (const tab of await drawer.getByRole('tab').all()) {
    await tab.click();
    const collapsed = drawer.locator('[aria-expanded="false"]');
    for (let opened = 0; opened < 100 && (await collapsed.count()) > 0; opened++) {
      await collapsed.first().click();
    }
    await expect(collapsed).toHaveCount(0);
    await expect.poll(() => shortTargets(page, DIALOG_CONTROLS)).toEqual([]);
  }

  await drawer.getByRole('tab', { name: 'General' }).click();
  await page.getByTestId('profiles-settings-section').getByRole('button').first().click();
  await page.getByTestId('settings-profile-manage').click();
  await expect(page.getByTestId('profile-modal')).toBeVisible();
  await expect.poll(() => shortTargets(page, DIALOG_CONTROLS)).toEqual([]);
});
