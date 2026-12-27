import { type Page, test } from '@playwright/test';

/** Chooses the language before the page opens, as the language picker would. */
export async function setLanguage(page: Page, language: string): Promise<void> {
  const url = test.info().project.use.baseURL;
  if (!url) throw new Error('the project has no baseURL to set the language for');
  await page.context().addCookies([{ name: 'seed_language', value: language, url }]);
}
