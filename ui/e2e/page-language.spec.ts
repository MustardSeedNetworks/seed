import { expect, type Page } from '@playwright/test';
import { test } from './fixtures';
import { sidebarSettingsButton } from './helpers/auth';

/**
 * The daemon's texts are in the language the page shows, not in the browser's,
 * also behind a link, whose request cannot carry a header.
 */

const MISSING_CAPTURE = '/api/v1/captures/00000000-0000-4000-8000-000000000000';

async function keptLanguage(page: Page): Promise<string | undefined> {
  const cookies = await page.context().cookies();
  return cookies.find((cookie) => cookie.name === 'seed_language')?.value;
}

for (const { locale, language, refused } of [
  {
    locale: 'es-MX',
    language: 'es',
    refused: 'El nombre de usuario o la contraseña no son correctos.',
  },
  { locale: 'de-DE', language: 'en', refused: 'The username or password is not correct.' },
]) {
  test.describe(`first visit with a ${locale} browser`, () => {
    test.use({ locale, storageState: { cookies: [], origins: [] } });

    test('the daemon answers a sign-in in the language of the page', async ({ page }) => {
      await page.goto('/');
      await expect(page.getByTestId('login-submit')).toBeVisible();
      await expect(page.locator('html')).toHaveAttribute('lang', language);
      expect(await keptLanguage(page)).toBe(language);

      const answer = page.waitForResponse('**/api/v1/auth/login');
      await page.getByTestId('login-username').fill('nobody');
      await page.getByTestId('login-password').fill('not the password');
      await page.getByTestId('login-submit').click();
      expect((await (await answer).json()).message).toBe(refused);
    });
  });
}

for (const { locale, from, to, label, missing } of [
  { locale: 'es-ES', from: 'es', to: 'en', label: 'Idioma', missing: 'Capture not found' },
  {
    locale: 'en-US',
    from: 'en',
    to: 'es',
    label: 'Language',
    missing: 'No se encontró la captura',
  },
]) {
  test.describe(`the page switched to ${to} in a ${locale} browser`, () => {
    test.use({ locale });

    test('a download answers in the new language, and another tab follows', async ({
      page,
      context,
    }) => {
      // The suite's saved session carries the language of the browser it was made in.
      await context.clearCookies({ name: 'seed_language' });
      await page.goto('/');
      await expect(page.locator('html')).toHaveAttribute('lang', from);
      const other = await context.newPage();
      await other.goto('/');
      await expect(other.locator('html')).toHaveAttribute('lang', from);

      await sidebarSettingsButton(page).click();
      const section = page.getByTestId('appearance-settings-section');
      await section.getByRole('button', { expanded: false }).click();
      await section.getByLabel(label).selectOption(to);
      await expect(page.locator('html')).toHaveAttribute('lang', to);
      expect(await keptLanguage(page)).toBe(to);

      await other.evaluate(() => window.dispatchEvent(new Event('focus')));
      await expect(other.locator('html')).toHaveAttribute('lang', to);

      await page.goto(MISSING_CAPTURE);
      await expect(page.locator('body')).toContainText(missing);
    });
  });
}
