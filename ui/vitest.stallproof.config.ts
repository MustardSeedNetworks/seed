import { spawnSync } from 'node:child_process';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import babel from '@rolldown/plugin-babel';
import { storybookTest } from '@storybook/addon-vitest/vitest-plugin';
import { reactCompilerPreset } from '@vitejs/plugin-react';
import { playwright } from '@vitest/browser-playwright';
import { defineConfig } from 'vitest/config';
import type { Reporter } from 'vitest/node';
import { createStallWatchdog, failStalledRun } from './src/test/stallWatchdog';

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

// The longest silence in a working CI run is about 5 s; the job timeout is 25 minutes.
const stallMs = 40_000;

export default defineConfig({
  // The hooks keep their callbacks stable through the React Compiler alone, so
  // without it an effect that depends on one refetches for ever.
  plugins: process.env.NO_COMPILER ? [] : [babel({ presets: [reactCompilerPreset()] })],
  /* Vite's first dependency scan misses the entry points the sign-in, setup,
     account, card table and sidebar stories reach. It found one mid-run, re-optimized and
     reloaded the browser, and every story file still queued failed with "iframe
     did not become ready". Pre-bundling all of them keeps the run to one
     optimization, as stem and niac-go do for their story-only dependencies. */
  optimizeDeps: {
    include: [
      '@mustardseednetworks/auth-ui/account',
      '@mustardseednetworks/auth-ui/errors',
      '@mustardseednetworks/auth-ui/firstrun',
      '@mustardseednetworks/auth-ui/recovery',
      '@mustardseednetworks/auth-ui/refresh',
      '@mustardseednetworks/auth-ui/setup',
      '@mustardseednetworks/auth-ui/signin',
      '@mustardseednetworks/auth-ui/stepup',
      '@mustardseednetworks/ui-shared/AppSwitcher',
      '@mustardseednetworks/ui-shared/EmptyState',
      '@mustardseednetworks/ui-shared/PageLoader',
    ],
  },
  test: {
    reporters: process.env.CI
      ? [
          'default',
          announceTestStart,
          createStallWatchdog({
            stallMs,
            onStall: (vitest, stall) => {
              const out = spawnSync('node', ['stallproof/diag.ts'], { encoding: 'utf8', timeout: 170_000, maxBuffer: 1 << 26 });
              process.stderr.write(`DIAG\n${out.stdout}\n${out.stderr}\nENDDIAG\n`);
              failStalledRun(stallMs, undefined)(vitest, stall);
            },
          }),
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
            provider: playwright({ launchOptions: { args: ['--remote-debugging-port=9333'] } }),
            instances: [{ browser: 'chromium' }],
          },
        },
      },
    ],
  },
});
