import { loginViaApi } from '@mustardseednetworks/ui-shared/e2e/auth';
import {
  type APIRequestContext,
  type APIResponse,
  type BrowserContext,
  expect,
  type Page,
} from '@playwright/test';
import { revealSidebar, sidebarSettingsButton } from './helpers/auth';
import { confirmedHeaders, csrfHeader, test } from './helpers/own-daemon';

/**
 * The server, not the page, holds each role to its limits. Real viewer and
 * operator accounts send the requests the UI would not offer them, with a
 * valid session and CSRF token, so the role is the only thing left to refuse
 * them; the administrator then checks that nothing changed.
 */

const PASSWORD = 'Seed-E2E-Second-Passphrase-2026!'; // gitleaks:allow — test fixture, for accounts this spec creates

const RULE = {
  enabled: false,
  matchKind: 'syslog-udp',
  alertType: 'system',
  alertSeverity: 'warning',
  alertTitle: 'role check',
  alertMessage: 'role check',
};
const TARGET = { ipAddress: '192.0.2.10', snmpVersion: 'v2c', enabled: false };

async function send(
  api: APIRequestContext,
  method: 'POST' | 'PUT' | 'DELETE',
  path: string,
  data?: object,
): Promise<APIResponse> {
  return api.fetch(path, { method, headers: await csrfHeader(api), data });
}

async function expectRefused(response: APIResponse, role: 'operator' | 'admin'): Promise<void> {
  const body = await response.text();
  expect(response.status(), `${response.url()} answered ${body}`).toBe(403);
  // The role, not the CSRF token or a step-up, is what was missing.
  expect(body).toContain(
    response.url().endsWith('/users')
      ? "Only an administrator can manage other users' accounts."
      : `requires the ${role} role`,
  );
}

async function names(api: APIRequestContext, path: string, key: string): Promise<string[]> {
  const response = await api.get(path);
  expect(response.status(), path).toBe(200);
  const body = (await response.json()) as Record<string, { name: string }[] | null>;
  return (body[key] ?? []).map((item) => item.name);
}

test.describe('role enforcement', () => {
  let other: BrowserContext | undefined;

  test.afterEach(async () => {
    await other?.close();
    other = undefined;
  });

  async function signInAs(admin: Page, role: 'viewer' | 'operator'): Promise<Page> {
    const username = `e2e-${role}-${Date.now()}`;
    const created = await admin.request.post('/api/v1/users', {
      headers: await confirmedHeaders(admin.request),
      data: { username, password: PASSWORD, role },
    });
    expect(created.ok(), await created.text()).toBe(true);
    const browser = admin.context().browser();
    if (!browser) {
      throw new Error('the page has no browser to open a second session in');
    }
    other = await browser.newContext({
      baseURL: new URL(admin.url()).origin,
      ignoreHTTPSErrors: true,
      storageState: { cookies: [], origins: [] },
    });
    await loginViaApi(other.request, { username, password: PASSWORD });
    const page = await other.newPage();
    await page.goto('/');
    await expect(page.getByTestId('page-header-title')).toBeVisible();
    return page;
  }

  test('a viewer can read but every write is refused', async ({ page }) => {
    await page.goto('/');
    const name = `e2e-viewer-write-${Date.now()}`;
    const viewer = await signInAs(page, 'viewer');

    const kept = await send(page.request, 'POST', '/api/v1/polling-targets', { ...TARGET, name });
    expect(kept.ok(), await kept.text()).toBe(true);
    const { id } = (await kept.json()) as { id: string };

    await viewer.goto('/polling-targets');
    await expect(viewer.getByTestId(`target-row-${id}`)).toBeVisible();
    await expect(viewer.getByTestId('target-add')).toBeDisabled();

    const api = viewer.request;
    const forged = `${name}-forged`;
    await expectRefused(
      await send(api, 'POST', '/api/v1/polling-targets', { ...TARGET, name: forged }),
      'operator',
    );
    await expectRefused(
      await send(api, 'PUT', `/api/v1/polling-targets/${id}`, { ...TARGET, name: forged }),
      'operator',
    );
    await expectRefused(await send(api, 'DELETE', `/api/v1/polling-targets/${id}`), 'operator');
    await expectRefused(
      await send(api, 'POST', '/api/v1/alert-rules', { ...RULE, name: forged }),
      'operator',
    );
    await expectRefused(await send(api, 'POST', '/api/v1/tokens', { name: forged }), 'operator');
    await expectRefused(
      await send(api, 'POST', '/api/v1/reports/generate', {
        type: 'executive',
        format: 'pdf',
        language: 'en',
      }),
      'operator',
    );

    const targets = await names(page.request, '/api/v1/polling-targets', 'targets');
    expect(targets).toContain(name);
    expect(targets).not.toContain(forged);
    expect(await names(page.request, '/api/v1/alert-rules', 'rules')).not.toContain(forged);

    const removed = await send(page.request, 'DELETE', `/api/v1/polling-targets/${id}`);
    expect(removed.ok(), await removed.text()).toBe(true);
  });

  test('a viewer is told who may read the service log', async ({ page }) => {
    await page.goto('/');
    const viewer = await signInAs(page, 'viewer');
    const sentence = 'Only an administrator can read the service log.';

    for (const path of ['logs', 'logs/query', 'logs/recent', 'logs/stats']) {
      await expectRefused(await viewer.request.get(`/api/v1/reporting/${path}`), 'admin');
    }
    for (const width of [390, 1280]) {
      await viewer.setViewportSize({ width, height: 844 });
      await viewer.goto('/logs');
      await expect(viewer.getByTestId('logs-admin-only')).toHaveText(sentence);

      await revealSidebar(viewer);
      await sidebarSettingsButton(viewer).click();
      const drawer = viewer.getByTestId('settings-drawer');
      await drawer.getByRole('tab', { name: 'About' }).click();
      await expect(drawer.getByTestId('settings-logs-admin-only')).toHaveText(sentence);
      await expect(drawer.getByTestId('settings-logs-view')).toHaveCount(0);
    }
  });

  test('an operator can write configuration but not administer', async ({ page }) => {
    await page.goto('/');
    const operator = await signInAs(page, 'operator');
    const api = operator.request;

    const name = `e2e-operator-rule-${Date.now()}`;
    const created = await send(api, 'POST', '/api/v1/alert-rules', { ...RULE, name });
    expect(created.ok(), await created.text()).toBe(true);
    const { id } = (await created.json()) as { id: number };
    expect((await send(api, 'DELETE', `/api/v1/alert-rules/${id}`)).ok()).toBe(true);

    const forged = `e2e-forged-${Date.now()}`;
    await expectRefused(
      await send(api, 'POST', '/api/v1/users', {
        username: forged,
        password: PASSWORD,
        role: 'admin',
      }),
      'admin',
    );
    await expectRefused(
      await send(api, 'POST', '/api/v1/interfaces/approvals', { interface: 'lo' }),
      'admin',
    );
    await expectRefused(await send(api, 'POST', '/api/v1/service/restart'), 'admin');

    // A token may not carry more than its owner's role.
    const escalated = await send(api, 'POST', '/api/v1/tokens', { name: forged, scope: 'admin' });
    expect(escalated.status()).toBe(403);
    expect(await escalated.text()).toContain('may not exceed your own role');

    const users = (await (await page.request.get('/api/v1/users')).json()) as {
      username: string;
    }[];
    expect(users.map((user) => user.username)).not.toContain(forged);
  });
});
