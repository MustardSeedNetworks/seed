import { expect, type Page } from '@playwright/test';
import { test } from './fixtures';
import { sidebarSettingsButton } from './helpers/auth';
import { test as trialTest } from './helpers/own-daemon';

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

const SETTINGS_TABS = [
  'General',
  'Network & Discovery',
  'Tests',
  'Alert delivery',
  'Account',
  'About',
];

const PHONE = { viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true };

test.use(PHONE);
trialTest.use(PHONE);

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

async function openSettings(page: Page, tab: string): Promise<void> {
  await page.goto('/link');
  await page.getByTestId('mobile-menu-toggle').click();
  await sidebarSettingsButton(page).click();
  await page.getByTestId('settings-drawer').getByRole('tab', { name: tab, exact: true }).click();
}

for (const tab of SETTINGS_TABS) {
  test(`every control in settings, ${tab}, is easy to tap`, async ({ page }) => {
    test.slow();
    await openSettings(page, tab);
    const collapsed = page.getByTestId('settings-drawer').locator('[aria-expanded="false"]');
    for (let opened = 0; opened < 100 && (await collapsed.count()) > 0; opened++) {
      await collapsed.first().click();
    }
    await expect(collapsed).toHaveCount(0);
    await expect.poll(() => shortTargets(page, DIALOG_CONTROLS)).toEqual([]);
  });
}

test('every control in the profile manager is easy to tap', async ({ page }) => {
  await openSettings(page, 'General');
  await page.getByTestId('profiles-settings-section').getByRole('button').first().click();
  await page.getByTestId('settings-profile-manage').click();
  await expect(page.getByTestId('profile-modal')).toBeVisible();
  await expect.poll(() => shortTargets(page, DIALOG_CONTROLS)).toEqual([]);
});

trialTest('every control on /device-configs and in its form is easy to tap', async ({ page }) => {
  await page.goto('/device-configs');
  await expect(page.getByTestId('config-target-add')).toBeVisible();
  await expect.poll(() => shortTargets(page, PAGE_CONTROLS)).toEqual([]);
  await page.getByTestId('config-target-add').click();
  await expect(page.getByRole('dialog')).toBeVisible();
  await expect.poll(() => shortTargets(page, DIALOG_CONTROLS)).toEqual([]);
});
