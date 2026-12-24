import { AUTH_STORAGE_STATE } from '@mustardseednetworks/ui-shared/e2e/auth';
import { defineConfig, devices } from '@playwright/test';

/**
 * Playwright E2E Test Configuration
 *
 * Comprehensive browser testing for critical user flows:
 * - Authentication (login/logout)
 * - Dashboard card rendering
 * - Settings save/load
 * - Network discovery
 * - WiFi troubleshooting
 * - Speed testing
 * - WebSocket connectivity
 *
 * Browsers: Chromium, Firefox, WebKit (Safari), Edge
 * Viewports: Desktop, Tablet, Mobile
 */
/**
 * The suite needs a running seed daemon, not a bare dev server, so there is no
 * sensible default to fall back to. Failing here with the command to run beats
 * pointing every spec at a port nothing is listening on and reporting a wall
 * of "element(s) not found".
 */
function requireBaseURL(): string {
  const fromEnv = process.env.E2E_BASE_URL;
  if (fromEnv) {
    return fromEnv;
  }
  throw new Error(
    'E2E_BASE_URL is not set. Run the suite through ./scripts/run-e2e.sh, which ' +
      'builds seed, starts it on a free port and exports E2E_BASE_URL:\n\n' +
      '  ./scripts/run-e2e.sh --project=chromium\n\n' +
      'To use a daemon you already have running, set it yourself:\n\n' +
      '  E2E_BASE_URL=https://127.0.0.1:8443 npx playwright test\n',
  );
}

const SERIAL_SPEC = /\.serial\.spec\.ts$/;

export default defineConfig({
  testDir: './e2e',
  fullyParallel: true,
  forbidOnly: !!process.env.CI,
  // retries 1 (not 2) — one retry is enough to dodge transient flakes; the
  //   second retry was costing ~30s × N flaky tests with no incremental signal.
  // workers 4 in CI (bumped from 2 in PR-2.5) — GH Actions ubuntu-latest is
  //   4-vCPU; running 4 workers fills the box. The matrix in ci.yml further
  //   splits the suite across 4 shards per browser, so each runner sees only
  //   ~46 tests and the wall-clock per browser drops from ~17 min (workers=2,
  //   single shard) to ~5 min (workers=4, 4 shards) — and to ~2 min once the
  //   failing-test backlog from PRs 1–5 is cleared.
  retries: process.env.CI ? 1 : 0,
  workers: process.env.CI ? 4 : 1,
  // 60s per test. 30s was tight for the slower webkit flows once the daemon
  // was cold. auth-complete.spec.ts still lowers its own describe to 45s.
  timeout: 60_000,
  // 20 minutes for the whole suite, under the 25-minute timeout-minutes on
  // the e2e and e2e-smoke jobs. Playwright then fails the run itself, and
  // the report upload still has time before the runner is killed. Setup
  // steps (npm ci, artifact download) sit outside this cap.
  globalTimeout: 20 * 60 * 1000,
  expect: {
    timeout: 10000,
  },
  // One real login at suite start, persisted to AUTH_STORAGE_STATE. Specs
  // import `test` from e2e/fixtures.ts, which swaps that path for a session
  // each worker signs in once and carries from test to test.
  globalSetup: './e2e/global-setup.ts',
  reporter: [
    ['./e2e/even-shards.ts'],
    ['html', { outputFolder: 'playwright-report' }],
    ['list'],
    ['json', { outputFile: 'playwright-report/results.json' }],
  ],
  use: {
    baseURL: requireBaseURL(),
    // Keep the failing attempt's evidence even when its retry passes.
    trace: 'retain-on-failure',
    screenshot: 'only-on-failure',
    video: 'on-first-retry',
    // Gated to local dev only. CI is expected to provision a CA-trusted
    // cert (the seed binary's self-signed cert is fine for laptop work but
    // CI MUST enforce real TLS per E2E_CONVENTIONS). If a CI run needs the
    // self-signed fallback, set PLAYWRIGHT_IGNORE_HTTPS_ERRORS=true in the
    // workflow env — that override is honored below.
    ignoreHTTPSErrors: process.env.PLAYWRIGHT_IGNORE_HTTPS_ERRORS === 'true' || !process.env.CI,
    // Stands for the suite session; e2e/fixtures.ts resolves it to the
    // worker's own (refresh tokens rotate, so contexts cannot share one).
    // Specs that need an unauthenticated context (auth-complete.spec.ts,
    // first-run-*.spec.ts) override with
    // test.use({ storageState: { cookies: [], origins: [] } }).
    storageState: AUTH_STORAGE_STATE,
    // Each worker signs in from its own client address. The daemon lets one
    // address hold two password hashes at once and answers a third with 429
    // (internal/api/hash_guard.go); four workers all on loopback tripped that
    // cap, and a login that drew the 429 waited out loginAndAwaitDashboard
    // (seed#4004). scripts/e2e-daemon.sh trusts X-Forwarded-For from loopback
    // only for this suite. The config is loaded in every worker process, which
    // is where TEST_PARALLEL_INDEX is set.
    extraHTTPHeaders: {
      'X-Forwarded-For': `198.51.100.${10 + Number(process.env.TEST_PARALLEL_INDEX ?? 0)}`,
    },
  },
  projects: [
    // Specs that change the shared admin account (a second factor, say) run
    // here, alone, before either browser project starts: a parallel spec that
    // signs in for real would otherwise hit the changed account mid-test.
    {
      name: 'serial-admin',
      testMatch: SERIAL_SPEC,
      workers: 1,
      use: { ...devices['Desktop Chrome'] },
    },
    // Per msn-docs-internal/05-Engineering/E2E_CONVENTIONS.md, only chromium
    // (covers Chrome and Edge — same engine) and webkit (covers Safari) are
    // supported. The previous firefox/edge/mobile-chrome/mobile-safari/tablet
    // entries were configured but never invoked in CI, lying about coverage.
    {
      name: 'chromium',
      testIgnore: SERIAL_SPEC,
      dependencies: ['serial-admin'],
      use: { ...devices['Desktop Chrome'] },
    },
    {
      name: 'webkit',
      testIgnore: SERIAL_SPEC,
      dependencies: ['serial-admin'],
      use: { ...devices['Desktop Safari'] },
    },
  ],
  // No webServer. There used to be one starting `npm run dev` and waiting on
  // http://localhost:5173 — a URL nothing ever listened on, since vite.config
  // pins the dev server to port 3000. It could only ever time out after two
  // minutes, and it would not have worked at the right port either: the dev
  // server proxies nothing to the backend, while global-setup calls
  // /api/v1/setup/status against a real seed daemon.
  //
  // scripts/run-e2e.sh is the entry point. It builds the frontend and backend,
  // starts seed on a free port, waits for /__version, and exports
  // E2E_BASE_URL — which is why CI never hit any of this.
});
