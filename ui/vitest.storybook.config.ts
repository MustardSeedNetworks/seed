import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { storybookTest } from '@storybook/addon-vitest/vitest-plugin';
import { playwright } from '@vitest/browser-playwright';
import { defineConfig } from 'vitest/config';
import type { Reporter } from 'vitest/node';
import { createRunEndWatchdog, failStalledRun } from './src/test/runEndWatchdog';

const currentDir = dirname(fileURLToPath(import.meta.url));

// Outside a terminal the default reporter prints a file only once it has
// finished, so a browser run that stalls mid-file (#3283) ends at the job
// timeout without naming the story it was in. Announcing each test as it
// starts means a hung CI log names the test that started and never finished.
// A terminal already shows the running tests live.
const announceTestStart: Reporter = {
  onTestCaseReady(testCase) {
    process.stdout.write(`started ${testCase.module.relativeModuleId} > ${testCase.fullName}\n`);
  },
};

// The last story file ends its run within seconds when nothing is stuck; the
// job timeout is 25 minutes.
const runEndStallMs = 60_000;

export default defineConfig({
  /* Vite's first dependency scan misses auth-ui/firstrun (reached from the
     login and setup stories), ui-shared/EmptyState (reached from the card
     table stories) and ui-shared/AppSwitcher (reached from the sidebar story).
     It found them mid-run, re-optimized and reloaded the
     browser, and every story file still queued failed with "iframe did not
     become ready". Pre-bundling them keeps the run to one optimization, as stem
     and niac-go do for their story-only dependencies. */
  optimizeDeps: {
    include: [
      '@mustardseednetworks/auth-ui/firstrun',
      '@mustardseednetworks/ui-shared/EmptyState',
      '@mustardseednetworks/ui-shared/AppSwitcher',
    ],
  },
  test: {
    reporters: process.env.CI
      ? [
          'default',
          announceTestStart,
          createRunEndWatchdog({ stallMs: runEndStallMs, onStall: failStalledRun(runEndStallMs) }),
          'hanging-process',
        ]
      : ['default'],
    projects: [
      {
        extends: true,
        plugins: [
          storybookTest({
            configDir: resolve(currentDir, '.storybook'),
          }),
        ],
        test: {
          name: 'storybook',
          browser: {
            enabled: true,
            headless: true,
            provider: playwright({}),
            instances: [{ browser: 'chromium' }],
          },
        },
      },
    ],
  },
});
