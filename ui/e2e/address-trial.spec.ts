import { skipSetupWizard } from '@mustardseednetworks/ui-shared/e2e/auth';
import { setLanguage } from '@mustardseednetworks/ui-shared/e2e/languageLayout';
import { expect, type Locator, type Page } from '@playwright/test';
import { test } from './fixtures';
import { sidebarSettingsButton } from './helpers/auth';

/**
 * A fixed address on Linux is on trial until someone keeps it. The interface is
 * a made-up one: the daemon under test may change none.
 */

const SETTINGS = /\/api\/v1\/telemetry\/ipconfig\/settings(\/keep|\/end-trial|\/reset)?$/;
const NOTHING = { onTrial: false, kept: false, secondsLeft: 0, canKeep: true, removed: false };
const ON_DHCP = { interface: 'eth0', mode: 'dhcp', address: '192.0.2.40', seeds: NOTHING };
const FIXED = { ...ON_DHCP, mode: 'static', address: '192.0.2.10', netmask: '255.255.255.0' };
const SET = { ...NOTHING, address: '192.0.2.10/24' };

async function simulate(page: Page, cut: () => boolean = () => false): Promise<string[]> {
  const requests: string[] = [];
  let state: object = ON_DHCP;
  let before = state;
  await page.route(SETTINGS, async (route) => {
    const request = route.request();
    const verb = SETTINGS.exec(request.url())?.[1] ?? '';
    if (cut()) {
      await route.abort('connectionreset');
      return;
    }
    if (request.method() === 'GET') {
      await route.fulfill({ json: state });
      return;
    }
    requests.push(`${request.method()}${verb}`);
    if (verb === '/keep') {
      state = { ...FIXED, seeds: { ...SET, kept: true } };
    } else if (verb === '/end-trial') {
      state = before;
    } else if (verb === '/reset') {
      state = ON_DHCP;
    } else {
      before = state;
      state = { ...FIXED, seeds: { ...SET, onTrial: true, secondsLeft: 300 } };
    }
    await route.fulfill({ json: { status: 'ok', message: '' } });
  });
  return requests;
}

async function fits(section: Locator): Promise<void> {
  expect(await section.evaluate((e) => e.scrollWidth <= e.clientWidth)).toBe(true);
}

const TEXTS = {
  en: {
    tab: 'Network & Discovery',
    fixed: 'Static',
    address: /^IP Address/,
    apply: 'Apply IP Settings',
    keep: 'Keep it',
    end: 'Go back now',
    back: "Back to the system's own settings",
  },
  es: {
    tab: 'Red y descubrimiento',
    fixed: 'Estática',
    address: /^Dirección IP/,
    apply: 'Aplicar configuración IP',
    keep: 'Conservar',
    end: 'Deshacer ahora',
    back: 'Volver a la configuración del sistema',
  },
} as const;

for (const language of ['en', 'es'] as const) {
  for (const width of [390, 1280]) {
    test(`an address is tried, kept and taken back (${language}, ${width} px)`, async ({
      page,
    }) => {
      const text = TEXTS[language];
      await skipSetupWizard(page);
      const requests = await simulate(page);
      await setLanguage(page, 'language', language);
      await page.goto('/');
      await sidebarSettingsButton(page).click();
      await page.setViewportSize({ width, height: 900 });
      await page.getByRole('tab', { name: text.tab }).click();
      const section = page.getByTestId('network-settings-section');
      await section.getByRole('button', { expanded: false }).click();
      await expect(section.getByTestId('address-trial-hint')).toBeVisible();

      await section.getByText(text.fixed, { exact: true }).click();
      await section.getByLabel(text.address).fill('192.0.2.10');
      await fits(section);
      await section.screenshot({ path: test.info().outputPath('form.png') });
      await section.getByRole('button', { name: text.apply }).click();
      await expect(section.getByTestId('address-trial-time')).toContainText('4:5');
      await expect(section.getByRole('button', { name: text.apply })).toBeDisabled();
      await fits(section);
      await section.screenshot({ path: test.info().outputPath('trial.png') });

      await section.getByRole('button', { name: text.keep }).click();
      await expect(section.getByTestId('address-trial-time')).toHaveCount(0);
      await fits(section);
      await section.screenshot({ path: test.info().outputPath('kept.png') });

      await section.getByLabel(text.address).fill('192.0.2.11');
      await section.getByRole('button', { name: text.apply }).click();
      await section.getByRole('button', { name: text.end }).click();
      await expect(section.getByRole('button', { name: text.end })).toHaveCount(0);
      await section.getByRole('button', { name: text.back }).click();
      await expect(section.getByTestId('address-trial')).toHaveCount(0);
      expect(requests).toEqual(['PUT', 'POST/keep', 'PUT', 'POST/end-trial', 'POST/reset']);
    });
  }
}

test('the new address stays on the page when the change cuts the connection', async ({ page }) => {
  let cut = false;
  await skipSetupWizard(page);
  await simulate(page, () => cut);
  await page.goto('/');
  await sidebarSettingsButton(page).click();
  await page.getByRole('tab', { name: TEXTS.en.tab }).click();
  const section = page.getByTestId('network-settings-section');
  await section.getByRole('button', { expanded: false }).click();
  await section.getByText(TEXTS.en.fixed, { exact: true }).click();
  await section.getByLabel(TEXTS.en.address).fill('192.0.2.10');
  cut = true;
  await section.getByRole('button', { name: TEXTS.en.apply }).click();
  const retry = section.getByTestId('ip-load-error').getByRole('button', { name: 'Try again' });
  await expect(retry).toBeVisible();
  await expect(section.getByRole('link', { name: /^192\.0\.2\.10/ })).toBeVisible();
  await expect(section.getByTestId('address-trial-moved')).toContainText('keep the change');
  await section.screenshot({ path: test.info().outputPath('cut.png') });
  cut = false;
  await retry.click();
  await expect(section.getByTestId('address-trial-moved')).toHaveCount(0);
});
