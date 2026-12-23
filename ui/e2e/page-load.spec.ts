import { expect } from '@playwright/test';
import { test } from './fixtures';

/**
 * A tab opened before an update names page files the server no longer has. One
 * failed load must reload into the current build, not replace the whole app
 * with an error; a page that still will not load says so on that page only.
 */
const SECURITY_PAGE = /\/assets\/SecurityPage-[^/]+\.js$/;

test('a page file that fails once loads after one reload', async ({ page }) => {
  let blocked = 0;
  await page.route(SECURITY_PAGE, (route) => {
    blocked += 1;
    return blocked === 1 ? route.abort() : route.continue();
  });
  await page.goto('/dashboard');
  await expect(page.getByTestId('page-header-title')).toBeVisible();

  await page.getByTestId('sidebar-desktop').getByTestId('sidebar-nav-security').click();

  await expect(page.getByTestId('page-header-title')).toHaveText('Security');
  await expect(page).toHaveURL(/\/security$/);
  expect(blocked, 'the file was asked for again').toBe(2);
});

test('a page file that never loads leaves the rest of the app working', async ({ page }) => {
  await page.route(SECURITY_PAGE, (route) => route.abort());
  await page.goto('/dashboard');
  await expect(page.getByTestId('page-header-title')).toBeVisible();
  const rail = page.getByTestId('sidebar-desktop');

  await rail.getByTestId('sidebar-nav-security').click();
  await expect(page.getByTestId('page-load-error')).toContainText('Seed was updated');

  await rail.getByTestId('sidebar-nav-link').click();
  await expect(page.getByTestId('page-header-title')).toHaveText('Link');
  await expect(page.getByTestId('page-load-error')).toHaveCount(0);
});
