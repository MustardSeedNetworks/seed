import { SCREENSHOT_MATCH } from '@mustardseednetworks/ui-shared/e2e/screenshots';
import { defineConfig, devices } from '@playwright/test';

/**
 * The merge-queue UI visual gate (UI-C-GATE-FLEET): the built Storybook,
 * served statically, checked for off-scale controls and titles and compared
 * against screenshot baselines. Baselines come only from the ui-visual job's
 * pinned Playwright image (run it, or dispatch CI with update-snapshots),
 * never a Mac.
 */
const port = 6007;

export default defineConfig({
  testDir: './e2e-visual',
  snapshotPathTemplate: '{testDir}/__screenshots__/{arg}{ext}',
  forbidOnly: !!process.env.CI,
  reporter: process.env.CI ? [['list'], ['html', { open: 'never' }]] : 'list',
  fullyParallel: true,
  use: { timezoneId: 'UTC', baseURL: `http://127.0.0.1:${port}`, ...devices['Desktop Chrome'] },
  expect: { toHaveScreenshot: SCREENSHOT_MATCH },
  webServer: {
    command: `node ./node_modules/vite/bin/vite.js preview --outDir storybook-static --host 127.0.0.1 --port ${port} --strictPort`,
    url: `http://127.0.0.1:${port}/index.json`,
    reuseExistingServer: !process.env.CI,
  },
});
