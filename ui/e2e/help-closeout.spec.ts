import { disableAnimations, skipSetupWizard } from '@mustardseednetworks/ui-shared/e2e/auth';
import { expect, type Page } from '@playwright/test';
import axe from 'axe-core';
import { test } from './fixtures';

/**
 * help-closeout.spec.ts — what only the assembled app, against a daemon, can
 * show about help and tooltips: every route's own (?), tooltip and axe pass
 * with the drawer open, and that the daemon serves the UI hash.
 *
 * The drawer's content, Spanish copy, history behaviour and keyboard handling
 * are in HelpDrawer.test.tsx, HelpDrawer.stories.tsx and app.shell.test.tsx.
 */

async function expectAccessible(page: Page): Promise<void> {
  const result = await page.evaluate(async () => {
    const engine = (window as Window & { axe: typeof import('axe-core') }).axe;
    const report = await engine.run(
      {
        include: [
          [
            document.querySelector('[data-testid=help-drawer]')
              ? '[data-testid=help-drawer]'
              : 'button[aria-describedby], input[aria-describedby]',
          ],
        ],
      },
      // color-contrast belongs to the theme row (UI-SEED-7, seed#2647), which
      // has its own contrast acceptance and its own canonical palette. Judging
      // it here measured the rail gradient by hand and disagreed between
      // engines: webkit reports the gradient as a violation where chromium
      // reports it as incomplete.
      {
        runOnly: ['wcag2a', 'wcag2aa', 'wcag21aa'],
        rules: { 'color-contrast': { enabled: false } },
      },
    );
    return {
      violations: report.violations.map(({ id, nodes }) => ({
        id,
        nodes: nodes.map(({ html }) => html),
      })),
    };
  });
  await test
    .info()
    .attach('axe-results.json', { body: JSON.stringify(result), contentType: 'application/json' });
  expect(result.violations).toEqual([]);
}

test.beforeEach(async ({ page }) => {
  await skipSetupWizard(page);
  await disableAnimations(page);
  await page.emulateMedia({ reducedMotion: 'reduce' });
  await page.addInitScript({ content: axe.source });
});

for (const route of [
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
  '/autotest',
  '/topology',
  '/interfaces',
  '/device-configs',
  '/flows',
  '/alerts',
  '/dashboard',
]) {
  test(`accessible help and tooltip surfaces on ${route}`, async ({ page }) => {
    await page.goto(route);
    await expect(page.getByTestId('page-header-title')).toBeVisible();
    await expect(page.getByTestId('page-header-help-button')).toHaveAccessibleName(/help/i);
    // A `title` that only repeats the element's own text is a clipped-text
    // disclosure, not a tooltip: the value is already in the DOM, so a screen
    // reader reads it in full whatever the CSS clips (the truncated card
    // tables from #2708). A `title` carrying anything else is help content
    // locked in a surface that is neither focusable nor announced reliably,
    // which is what #2647 removed -- that stays banned.
    const titlesCarryingOwnContent = await page.locator('[title]').evaluateAll((nodes) =>
      nodes
        .map((node) => ({
          html: node.outerHTML.slice(0, 120),
          title: (node.getAttribute('title') ?? '').trim(),
          text: (node.textContent ?? '').trim(),
        }))
        .filter(({ title, text }) => title !== text),
    );
    expect(titlesCarryingOwnContent).toEqual([]);
    await expectAccessible(page);
    await page.getByTestId('page-header-help-button').click();
    await expect(page.getByTestId('help-drawer')).toBeVisible();
    await expectAccessible(page);
  });
}

test('the fresh embedded build reports a UI hash', async ({ request }) => {
  const response = await request.get('/__version');
  expect(response.ok()).toBe(true);
  const version: unknown = await response.json();
  expect(version).toMatchObject({ uiBuildHash: expect.stringMatching(/^[a-f0-9]{32}$/) });
  await test
    .info()
    .attach('version.json', { body: JSON.stringify(version), contentType: 'application/json' });
});
