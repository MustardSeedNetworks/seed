import { expect, type Locator, type Page } from '@playwright/test';
import { sidebarSettingsButton } from './helpers/auth';
import { test } from './helpers/own-daemon';

/**
 * The card switches in Settings. A profile stores only what was changed, and
 * reading that back once left every other card without settings, which stopped
 * the whole app, on every reload too (seed#4446).
 */

const SHOW = 'Show card';
const RUN = 'Include in Run All Tests';

const SWITCHES: { tab: string; section: string; label: string }[] = [
  { tab: 'Network & Discovery', section: 'Link', label: SHOW },
  { tab: 'Network & Discovery', section: 'Link', label: RUN },
  { tab: 'Network & Discovery', section: 'Discovery', label: SHOW },
  { tab: 'Network & Discovery', section: 'Discovery', label: RUN },
  { tab: 'Tests', section: 'DNS', label: SHOW },
  { tab: 'Tests', section: 'DNS', label: RUN },
  { tab: 'Tests', section: 'Health Checks', label: SHOW },
  { tab: 'Tests', section: 'Health Checks', label: RUN },
  { tab: 'Tests', section: 'Performance', label: 'Speedtest' },
  { tab: 'Tests', section: 'Performance', label: 'iPerf' },
];

const PROFILE_SETTINGS = /\/profiles\/[^/]+\/settings$/;
const PAGES = ['/', '/performance', '/security', '/path'];

async function section(page: Page, tab: string, name: string): Promise<Locator> {
  const drawer = page.getByTestId('settings-drawer');
  if (!(await drawer.isVisible())) await sidebarSettingsButton(page).click();
  await drawer.getByRole('tab', { name: tab }).click();
  const header = drawer.getByRole('tabpanel').getByRole('button', { name, exact: true });
  await expect(header).toBeVisible();
  if ((await header.getAttribute('aria-expanded')) === 'false') await header.click();
  return drawer.getByRole('region', { name, exact: true });
}

async function cardSwitch(page: Page, at: (typeof SWITCHES)[number]): Promise<Locator> {
  const name = at.label;
  return (await section(page, at.tab, at.section)).getByRole('switch', { name, exact: true });
}

async function unitsMenu(page: Page): Promise<Locator> {
  const drawer = page.getByTestId('settings-drawer');
  if (!(await drawer.isVisible())) await sidebarSettingsButton(page).click();
  await drawer.getByRole('tab', { name: 'General' }).click();
  const menu = drawer.getByLabel('Measurement Units');
  const header = drawer.getByRole('button', { name: 'Appearance', exact: true });
  await expect(header).toBeVisible();
  if ((await header.getAttribute('aria-expanded')) === 'false') await header.click();
  return menu;
}

async function states(page: Page): Promise<boolean[]> {
  const found: boolean[] = [];
  for (const at of SWITCHES) {
    found.push(await (await cardSwitch(page, at)).isChecked());
  }
  return found;
}

async function saved(page: Page, method: string, path: RegExp, act: () => Promise<unknown>) {
  const answer = page.waitForResponse(
    (r) => r.request().method() === method && path.test(new URL(r.url()).pathname),
  );
  await act();
  expect((await answer).status()).toBe(200);
}

/** Load the app afresh and check it is there, then every page a switch bears on. */
async function reopen(page: Page) {
  for (const path of [...PAGES, '/']) {
    await page.goto(path);
    await expect(page.getByTestId('page-header-title'), path).toBeVisible();
    await expect(page.getByTestId('error-boundary-fallback'), path).toHaveCount(0);
  }
}

test('every card switch saves, and is still set after a reload', async ({ page }) => {
  // Ten switches, twice, and five pages reopened each time: 3.4 min in WebKit on a busy runner.
  test.setTimeout(400_000);
  await reopen(page);
  const before = await states(page);
  for (const round of ['on', 'back']) {
    for (const at of SWITCHES) {
      const label = await cardSwitch(page, at);
      const was = await label.isChecked();
      await test.step(`${at.section} ${at.label} ${round}`, async () => {
        await saved(page, 'PATCH', PROFILE_SETTINGS, () => label.click());
        await expect(page.getByTestId('error-boundary-fallback')).toHaveCount(0);
        await expect(label).toBeChecked({ checked: !was });
      });
    }
    if (round === 'on') {
      // Saves of another section, and of the daemon's own settings.
      const units = await unitsMenu(page);
      await saved(page, 'PATCH', PROFILE_SETTINGS, () => units.selectOption('metric'));
      const speedtest = (await section(page, 'Tests', 'Performance')).getByRole('switch', {
        name: /^Enable Speedtest/,
      });
      await saved(page, 'PUT', /\/settings/, () => speedtest.click());
    }
    await reopen(page);
    expect(await states(page)).toEqual(before.map((on) => (round === 'on' ? !on : on)));
  }
});

test('two tabs that save different sections both keep theirs', async ({ page, context }) => {
  // Two tabs, each reloaded: about 45 s in WebKit on a CI runner.
  test.setTimeout(120_000);
  const other = await context.newPage();
  for (const tab of [page, other]) {
    await tab.goto('/');
    await expect(tab.getByTestId('page-header-title')).toBeVisible();
  }
  const dns = SWITCHES.find((at) => at.section === 'DNS');
  if (!dns) throw new Error('no DNS switch');
  const label = await cardSwitch(page, dns);
  const was = await label.isChecked();
  const select = await unitsMenu(other);
  const before = await select.inputValue();
  const after = before === 'metric' ? 'sae' : 'metric';
  await Promise.all([
    saved(page, 'PATCH', PROFILE_SETTINGS, () => label.click()),
    saved(other, 'PATCH', PROFILE_SETTINGS, () => select.selectOption(after)),
  ]);
  // A tab that saves shows what the other one saved, with no reload.
  const units = await unitsMenu(other);
  await saved(other, 'PATCH', PROFILE_SETTINGS, () => units.selectOption(before));
  await expect(await cardSwitch(other, dns)).toBeChecked({ checked: !was });

  for (const tab of [page, other]) {
    await tab.reload();
    const again = await cardSwitch(tab, dns);
    await expect(again).toBeChecked({ checked: !was });
    await expect(await unitsMenu(tab)).toHaveValue(before);
  }
  await saved(page, 'PATCH', PROFILE_SETTINGS, async () => (await cardSwitch(page, dns)).click());
});

test('editing a profile keeps the settings saved in it', async ({ page }) => {
  await page.goto('/');
  const units = await unitsMenu(page);
  const after = (await units.inputValue()) === 'metric' ? 'sae' : 'metric';
  await saved(page, 'PATCH', PROFILE_SETTINGS, () => units.selectOption(after));
  const manage = page.getByTestId('settings-profile-manage');
  if (!(await manage.isVisible())) {
    await page.getByTestId('settings-drawer').getByRole('button', { name: 'Profiles' }).click();
  }
  await manage.click();
  await page.getByTestId('profile-modal').getByRole('button', { name: 'Edit' }).first().click();
  const editor = page.getByTestId('profile-editor');
  await editor.getByLabel('Notes').fill('second floor');
  await saved(page, 'PUT', /\/profiles\/[^/]+$/, () =>
    editor.getByRole('button', { name: 'Save' }).click(),
  );
  await expect(editor).toBeHidden();

  await page.goto('/');
  await expect(await unitsMenu(page)).toHaveValue(after);
});
