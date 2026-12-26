import { AUTH_STORAGE_STATE } from '@mustardseednetworks/ui-shared/e2e/auth';
import { setLanguage } from '@mustardseednetworks/ui-shared/e2e/languageLayout';
import { expect, type Page } from '@playwright/test';
import { test } from './fixtures';

/**
 * The phone menu, and the rail beside the page. Both are ui-shared's; these
 * hold Seed to them in a browser, with Seed's router and Seed's drawers.
 */

test.use({ storageState: AUTH_STORAGE_STATE });

const menu = (page: Page) => page.getByTestId('sidebar-mobile');

async function openMenu(page: Page): Promise<void> {
  await page.goto('/link');
  await expect(page.getByTestId('page-header-title')).toBeVisible();
  await page.getByTestId('mobile-menu-toggle').click();
  await expect(menu(page).getByTestId('rail-help')).toBeVisible();
}

test.describe('the phone menu at 390px', () => {
  test.use({ viewport: { width: 390, height: 844 } });

  test('closes on the page that was chosen, and on browser back', async ({ page }) => {
    await openMenu(page);
    await menu(page).getByRole('link', { name: 'Security' }).click();
    await expect(page.getByTestId('page-header-title')).toHaveText('Security');
    await expect(menu(page)).toBeHidden();

    await page.getByTestId('mobile-menu-toggle').click();
    await page.goBack();
    await expect(page.getByTestId('page-header-title')).toHaveText('Link');
    await expect(menu(page)).toBeHidden();
  });

  test('shows the status and every action without scrolling', async ({ page }) => {
    await openMenu(page);
    for (const id of ['rail-status', 'rail-settings', 'rail-sign-out']) {
      await expect(menu(page).getByTestId(id)).toBeInViewport({ ratio: 1 });
    }
  });

  test('closes on Escape from a page link and gives the focus back', async ({ page }) => {
    await openMenu(page);
    // Not reached with Tab: Safari skips links unless a setting is changed.
    await menu(page).getByRole('link').first().focus();
    await page.keyboard.press('Escape');
    await expect(menu(page)).toBeHidden();
    await expect(page.getByTestId('mobile-menu-toggle')).toBeFocused();
  });

  for (const [action, drawer] of [
    ['rail-help', 'help-drawer'],
    ['rail-settings', 'settings-drawer'],
  ] as const) {
    test(`closes when ${action} opens its drawer`, async ({ page }) => {
      await openMenu(page);
      await menu(page).getByTestId(action).click();
      await expect(page.getByTestId(drawer)).toBeVisible();
      await expect(menu(page)).toBeHidden();
    });
  }

  test('keeps Tab inside while it is open', async ({ page }) => {
    await openMenu(page);
    // Back from the first control wraps to the last, and forward again to the first.
    for (const key of ['Shift+Tab', 'Tab', 'Tab']) {
      await page.keyboard.press(key);
      const inside = await menu(page).evaluate((el) => el.contains(document.activeElement));
      expect(inside, key).toBe(true);
    }
  });
});

test('a page opens in a new tab from the rail', async ({ page, context }) => {
  await page.setViewportSize({ width: 1280, height: 844 });
  await page.goto('/link');
  const opened = context.waitForEvent('page');
  await page.getByTestId('nav-item-security').click({ modifiers: ['ControlOrMeta'] });
  await expect((await opened).getByTestId('page-header-title')).toHaveText('Security');
  await expect(page.getByTestId('page-header-title')).toHaveText('Link');
});

test('the current page is in view in a low window, and only the list scrolls', async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 600 });
  await page.goto('/logs');
  const rail = page.getByTestId('sidebar-desktop');
  const logs = rail.getByTestId('nav-item-logs');
  await expect(logs).toBeInViewport({ ratio: 1 });
  for (const width of [64, 224]) {
    await rail.getByTestId('rail-collapse').click();
    await expect(rail).toHaveCSS('width', `${width}px`);
    await expect(logs).toBeInViewport({ ratio: 1 });
  }

  // A page that is in view already is opened without moving the list.
  const reports = rail.getByTestId('nav-item-reports');
  const before = await reports.boundingBox();
  await reports.click();
  await expect(reports).toHaveAttribute('aria-current', 'page');
  expect(await reports.boundingBox()).toEqual(before);

  await page.goBack();
  await page.setViewportSize({ width: 390, height: 600 });
  await page.getByTestId('mobile-menu-toggle').click();
  await expect(menu(page).getByTestId('nav-item-logs')).toBeInViewport({ ratio: 1 });
  expect(await page.evaluate(() => window.scrollY)).toBe(0);
});

// 640x360 is a 1280x720 window at 200 % zoom.
for (const [width, height, rail] of [
  [390, 844, false],
  [768, 1024, false],
  [640, 360, false],
  [1280, 720, true],
] as const) {
  test(`Spanish names fit and every control is in reach at ${width}x${height}`, async ({
    page,
  }) => {
    await setLanguage(page, 'language', 'es');
    await page.setViewportSize({ width, height });
    if (rail) await page.goto('/link');
    else await openMenu(page);
    const shown = rail ? page.getByTestId('sidebar-desktop') : menu(page);
    await expect(shown.getByRole('link').first()).toBeVisible();
    const cut = await shown
      .getByRole('link')
      .evaluateAll((links) =>
        links.filter((link) => link.scrollWidth > link.clientWidth).map((link) => link.textContent),
      );
    expect(cut).toEqual([]);
    for (const control of [shown.getByRole('link').last(), shown.getByTestId('rail-sign-out')]) {
      await control.scrollIntoViewIfNeeded();
      await expect(control).toBeInViewport({ ratio: 1 });
    }
    const overflow = await page.evaluate(
      () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
    );
    expect(overflow).toBe(0);
  });
}
