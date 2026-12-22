/**
 * a11y-routes.spec.ts — every page passes axe in a real browser (#388).
 *
 * The Storybook run gates each story, but a component with no story is
 * checked by nothing: 44 interactive components — the settings sections, most
 * cards, the sidebar, the page header, the login form — have none. Walking
 * every route in `pageRegistry` reaches them as the operator does, assembled,
 * in both engines and at both widths, which also catches what a story cannot:
 * duplicate ids and landmark structure across a whole page.
 *
 * The rest of FR-A11Y is here too: contrast in both themes, a layout that holds
 * at 200% zoom, and every control reached by Tab with a visible focus ring.
 */

import { axeViolations, keyboardReport } from '@mustardseednetworks/ui-shared/e2e/a11y';
import { AUTH_STORAGE_STATE, disableAnimations } from '@mustardseednetworks/ui-shared/e2e/auth';
import { findHorizontalOverflow } from '@mustardseednetworks/ui-shared/e2e/density';
import { expect, type Page } from '@playwright/test';
import axe from 'axe-core';
import { test } from './fixtures';
import { sidebarSettingsButton } from './helpers/auth';
import { expectFocused } from './helpers/focus';

const ROUTES = [
  '/link',
  '/network',
  '/path',
  '/wifi',
  '/security',
  '/performance',
  '/reports',
  '/logs',
  '/polling-targets',
  // The Groups tab on Devices: its own body, reached only by this link.
  '/polling-targets?tab=groups',
  '/ipam',
  '/lifecycle',
  '/ip-sla',
  '/topology',
  '/interfaces',
  '/device-configs',
  '/windows-inventory',
  '/flows',
  '/alerts',
  '/dashboard',
];

test.use({ storageState: AUTH_STORAGE_STATE });

test.beforeEach(async ({ page }) => {
  await disableAnimations(page);
  await page.emulateMedia({ reducedMotion: 'reduce' });
  await page.addInitScript({ content: axe.source });
});

for (const [width, colorScheme] of [
  [1440, 'light'],
  [1440, 'dark'],
  [390, 'light'],
] as const) {
  test.describe(`${width}px, ${colorScheme}`, () => {
    test.use({ colorScheme });
    test.beforeEach(async ({ page }) => {
      await page.setViewportSize({ width, height: 900 });
    });

    for (const route of ROUTES) {
      test(`${route} has no axe violations`, async ({ page }) => {
        await page.goto(route);
        await expect(page.getByTestId('page-header-title')).toBeVisible();
        await page.waitForLoadState('networkidle');
        expect(await axeViolations(page)).toEqual([]);
      });
    }

    test('the open settings drawer has no axe violations', async ({ page }) => {
      // Eighteen expansions and an axe pass over the full drawer: on webkit
      // under four CI workers that is over 30 s of real work, not a wait.
      test.slow();
      await page.goto('/link');
      await expect(page.getByTestId('page-header-title')).toBeVisible();
      if (width < 1024) await page.getByTestId('mobile-menu-toggle').click();
      await sidebarSettingsButton(page).click();
      const drawer = page.getByTestId('settings-drawer');
      await expect(drawer).toBeVisible();
      // Sections render their body only when expanded, and most of the
      // story-less components are those bodies. Expanding one can reveal a
      // nested collapsible, so repeat until nothing is left closed.
      const collapsed = drawer.locator('[aria-expanded="false"]');
      for (let opened = 0; opened < 100 && (await collapsed.count()) > 0; opened++) {
        await collapsed.first().click();
      }
      await expect(collapsed).toHaveCount(0);
      await page.waitForLoadState('networkidle');
      expect(await axeViolations(page, { within: '[data-testid="settings-drawer"]' })).toEqual([]);
    });

    test('the open help drawer has no axe violations', async ({ page }) => {
      await page.goto('/network');
      await page.getByTestId('page-header-help-button').click();
      await expect(page.getByTestId('help-drawer')).toBeVisible();
      expect(await axeViolations(page)).toEqual([]);
    });
  });
}

test.describe('signed out', () => {
  test.use({ storageState: { cookies: [], origins: [] } });

  for (const width of [1440, 390]) {
    test(`${width}px the sign-in page has no axe violations`, async ({ page }) => {
      await page.setViewportSize({ width, height: 900 });
      await page.goto('/');
      await expect(page.getByTestId('login-title')).toBeVisible();
      for (const colorScheme of ['light', 'dark'] as const) {
        await page.emulateMedia({ colorScheme });
        expect(await axeViolations(page), colorScheme).toEqual([]);
      }
    });
  }
});

test.describe('200% zoom', () => {
  // Browser zoom halves the CSS viewport: this is a 1280×800 window at 200%.
  test.use({ viewport: { width: 640, height: 400 } });

  for (const route of ROUTES) {
    test(`${route} clips nothing`, async ({ page }) => {
      await page.goto(route);
      await expect(page.getByTestId('page-header-title')).toBeVisible();
      await page.waitForLoadState('networkidle');
      expect(await findHorizontalOverflow(page)).toEqual([]);
    });
  }
});

test.describe('keyboard', () => {
  test.skip(({ browserName }) => browserName === 'webkit', 'Safari tabs to links only by setting');

  for (const route of ROUTES) {
    test(`${route} reaches every control with a visible focus ring`, async ({ page }) => {
      await page.goto(route);
      await expect(page.getByTestId('page-header-title')).toBeVisible();
      await page.waitForLoadState('networkidle');
      const { reached, ...problems } = await keyboardReport(page);
      expect(problems).toEqual({ withoutRing: [], unreached: [] });
      expect(reached).toBeGreaterThan(5);
    });
  }
});

/**
 * axe cannot see focus. These are the two keyboard properties it misses for
 * the shell's three overlays: Tab never leaves an open dialog, and Escape
 * closes it and hands focus back to the control that opened it, so a
 * keyboard operator is not dropped at the top of the page.
 */
test.describe('overlays keep and return keyboard focus', () => {
  const overlays = [
    {
      name: 'settings drawer',
      open: (page: Page) => sidebarSettingsButton(page),
      dialog: (page: Page) => page.getByTestId('settings-drawer'),
    },
    {
      name: 'help drawer',
      open: (page: Page) => page.getByTestId('page-header-help-button'),
      dialog: (page: Page) => page.getByTestId('help-drawer'),
    },
  ];

  for (const { name, open, dialog } of overlays) {
    test(`the ${name} traps Tab and restores focus on Escape`, async ({ page }) => {
      await page.setViewportSize({ width: 1440, height: 900 });
      await page.goto('/network');
      await expect(page.getByTestId('page-header-title')).toBeVisible();
      const trigger = open(page);
      await trigger.focus();
      await page.keyboard.press('Enter');
      await expect(dialog(page)).toBeVisible();

      for (const key of ['Tab', 'Shift+Tab']) {
        for (let presses = 0; presses < 40; presses++) {
          await page.keyboard.press(key);
          expect(
            await dialog(page).evaluate((root) => root.contains(document.activeElement)),
            `${key} #${presses + 1} left the ${name}`,
          ).toBe(true);
        }
      }

      await page.keyboard.press('Escape');
      await expect(dialog(page)).toBeHidden();
      await expectFocused(trigger);
    });
  }

  // The help drawer's chunk loads on first open, so it commits as a Suspense
  // retry and passive effects run after paint. A trap set up in one left the
  // drawer visible while focus, Tab and Escape still belonged to the page
  // (#3016). The observer runs after the commit's layout work and before any
  // later task, so it sees exactly what a keypress arriving then would.
  test('the help drawer holds focus from the commit that shows it', async ({ page }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await page.goto('/network');
    await expect(page.getByTestId('page-header-title')).toBeVisible();
    await page.evaluate(() => {
      const observer = new MutationObserver(() => {
        const drawer = document.querySelector('[data-testid="help-drawer"]');
        if (!drawer) return;
        observer.disconnect();
        document.body.dataset.focusAtCommit = String(drawer.contains(document.activeElement));
      });
      observer.observe(document.body, { childList: true, subtree: true });
    });
    await page.getByTestId('page-header-help-button').focus();
    await page.keyboard.press('Enter');
    await expect(page.getByTestId('help-drawer')).toBeVisible();
    expect(await page.evaluate(() => document.body.dataset.focusAtCommit)).toBe('true');
  });

  // WebKit sends no mouseleave when the drawer opens over a still pointer, so
  // the rail tooltip stays open beneath it and used to take this Escape (#2893).
  test('Escape closes the help drawer over a hovered rail tooltip', async ({ page }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await page.goto('/network');
    await expect(page.getByTestId('page-header-title')).toBeVisible();
    await page.getByTestId('rail-theme').hover();
    await expect(page.getByRole('tooltip')).toBeVisible();
    const trigger = page.getByTestId('page-header-help-button');
    await trigger.focus();
    await page.keyboard.press('Enter');
    await expect(page.getByTestId('help-drawer')).toBeVisible();

    await page.keyboard.press('Escape');
    await expect(page.getByTestId('help-drawer')).toBeHidden();
    await expectFocused(trigger);
  });

  test('the command palette traps Tab and closes on Escape', async ({ page }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await page.goto('/network');
    await expect(page.getByTestId('page-header-title')).toBeVisible();
    await page.keyboard.press('ControlOrMeta+k');
    // The Radix dialog node has no box of its own (its children are fixed),
    // so Playwright calls it hidden; its input is what the operator sees.
    const palette = page.getByRole('dialog');
    await expect(palette.getByRole('combobox')).toBeVisible();
    // The page behind is dimmed on purpose, so only the palette is judged.
    expect(await axeViolations(page, { within: '[role="dialog"]' })).toEqual([]);

    for (let presses = 0; presses < 20; presses++) {
      await page.keyboard.press('Tab');
      expect(
        await palette.evaluate((root) => root.contains(document.activeElement)),
        `Tab #${presses + 1} left the command palette`,
      ).toBe(true);
    }

    await page.keyboard.press('Escape');
    await expect(palette).toHaveCount(0);
  });
});
