import { skipSetupWizard } from '@mustardseednetworks/ui-shared/e2e/auth';
import { setLanguage } from '@mustardseednetworks/ui-shared/e2e/languageLayout';
import { expect, type Page } from '@playwright/test';
import { test } from './fixtures';
import { openAccountSettings } from './helpers/auth';

/**
 * A license or a trial that grants nothing, on every page and in Settings, in
 * both languages. Only the production key signs a license the suite's daemon
 * accepts, so its answer is stubbed; internal/api's license tests pin the
 * daemon to it.
 */

const LANGUAGES = ['en', 'es'] as const;

const free = {
  tier: 'Free',
  tierValue: 0,
  isTrialMode: false,
  canMintTokens: false,
  activated: false,
  features: [],
};
const fix = {
  file: '/etc/seed/.license',
  command: 'sudo -u seed seed license activate',
  shell: 'posix',
};

/** What the page says of each reason, and `next` where the step is not `fix`. */
const PROBLEMS = [
  {
    reason: 'misplaced',
    en: 'in a place Seed no longer reads',
    es: 'en un lugar que Seed ya no lee',
  },
  { reason: 'unreadable', en: 'cannot read your license file', es: 'no puede leer su archivo' },
  { reason: 'malformed', en: 'cannot be opened on this computer', es: 'no se puede abrir en este' },
  {
    reason: 'otherDevice',
    en: 'cannot be opened on this computer',
    es: 'no se puede abrir en este',
  },
  {
    reason: 'unverified',
    en: 'could not verify your license',
    es: 'no pudo verificar su licencia',
  },
  {
    reason: 'withdrawn',
    en: 'no longer valid',
    es: 'ya no es válida',
    next: { en: 'Settings > Account > License', es: 'Configuración > Cuenta > Licencia' },
  },
  {
    reason: 'trialStart',
    en: 'no valid start date',
    es: 'no tiene una fecha de inicio válida',
    next: { en: 'Set the date and time', es: 'Ajuste la fecha y la hora' },
  },
  // These are on every page only after a run on a higher edition.
  { reason: 'missing', previousTier: 'Pro', en: 'found no license', es: 'no encontró ninguna' },
  { reason: 'unavailable', previousTier: 'Pro', en: 'could not start', es: 'no pudo iniciar' },
  { reason: 'trialExpired', previousTier: 'Pro', en: 'trial has ended', es: 'ha terminado' },
];

async function stubLicense(page: Page, body: Record<string, unknown>): Promise<void> {
  await page.unroute('**/api/v1/license');
  await page.route('**/api/v1/license', (route) => route.fulfill({ json: { ...free, ...body } }));
}

for (const language of LANGUAGES) {
  test.describe(`a license that does not work, in ${language}`, () => {
    test.beforeEach(async ({ page }) => {
      await skipSetupWizard(page);
      await setLanguage(page, 'language', language);
    });

    test('is on every page with its next step', async ({ page }) => {
      const notice = page.getByTestId('license-notice');
      for (const { reason, previousTier, next, ...text } of PROBLEMS) {
        await stubLicense(page, { reason, previousTier, fix });
        for (const path of ['/', '/reports']) {
          await page.goto(path);
          await expect(notice, `${reason} on ${path}`).toContainText(text[language], {
            timeout: 10000,
          });
          await expect(notice).toContainText(next ? next[language] : fix.command);
        }
      }
    });

    test('is in Settings alone if the trial ended before the last run', async ({ page }) => {
      await stubLicense(page, { reason: 'trialExpired' });
      await page.goto('/');
      await openAccountSettings(page);
      await expect(page.getByTestId('license-problem')).toContainText(
        { en: 'Your trial has ended', es: 'Su período de prueba ha terminado' }[language],
      );
      await expect(page.getByTestId('license-notice')).toHaveCount(0);
    });

    test('counts the last day of a trial as less than a day', async ({ page }) => {
      await stubLicense(page, {
        tier: 'Trial',
        tierValue: 2,
        isTrialMode: true,
        activated: true,
        trialDaysLeft: 1,
      });
      await page.goto('/');
      await openAccountSettings(page);
      await page.getByTestId('license-settings-section').getByRole('button').first().click();
      await expect(page.getByTestId('license-expires')).toHaveText(
        { en: 'Less than a day of the trial left', es: 'Queda menos de un día de prueba' }[
          language
        ],
      );
    });
  });
}
