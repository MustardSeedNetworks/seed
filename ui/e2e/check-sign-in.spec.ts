import { once } from 'node:events';
import { createServer, type Server } from 'node:http';
import type { AddressInfo } from 'node:net';
import { skipSetupWizard } from '@mustardseednetworks/ui-shared/e2e/auth';
import { expect, type Page } from '@playwright/test';
import { test } from './fixtures';
import { sidebarSettingsButton } from './helpers/auth';
import { csrfHeader } from './helpers/own-daemon';

/**
 * HTTP, FHIR and LTI checks sign in with what an operator enters under
 * Settings > Tests.
 *
 * The server here records the Authorization header it is sent, which is the
 * only place the credentials may show up again.
 */

const PROBES = '/api/v1/telemetry/probes/settings';

// A save replaces the whole list of checks, so the tests here must not overlap.
test.describe.configure({ mode: 'default' });

interface Kind {
  id: 'http' | 'fhir' | 'lti';
  heading: string;
}

const KINDS: Kind[] = [
  { id: 'http', heading: 'HTTP Endpoints' },
  { id: 'fhir', heading: 'FHIR R4 Endpoints' },
  { id: 'lti', heading: 'LTI/LMS Education Endpoints' },
];

type StoredChecks = Record<`${Kind['id']}Endpoints`, object[]>;

let server: Server;
let base = '';
let authorization: string | undefined;

test.beforeAll(async () => {
  server = createServer((request, response) => {
    ({ authorization } = request.headers);
    response.setHeader('Content-Type', 'application/fhir+json');
    response.end(JSON.stringify({ resourceType: 'CapabilityStatement', fhirVersion: '4.0.1' }));
  }).listen(0, '127.0.0.1');
  await once(server, 'listening');
  base = `http://127.0.0.1:${(server.address() as AddressInfo).port}`;
});

test.afterAll(async () => {
  server.close();
  await once(server, 'close');
});

// The daemon is shared, so a run that stops half way must not leave its check.
test.afterEach(async ({ page }) => {
  const stored = (await (await page.request.get(PROBES)).json()) as StoredChecks;
  const others = (list: object[]): object[] =>
    list.filter((check) => !JSON.stringify(check).includes(base));
  const removed = await page.request.put(PROBES, {
    headers: await csrfHeader(page.request),
    data: {
      ...stored,
      httpEndpoints: others(stored.httpEndpoints),
      fhirEndpoints: others(stored.fhirEndpoints),
      ltiEndpoints: others(stored.ltiEndpoints),
    },
  });
  expect(removed.status()).toBe(200);
});

async function openTests(page: Page): Promise<void> {
  const loaded = page.waitForResponse((r) => r.url().endsWith(PROBES) && r.ok());
  await page.goto('/');
  await sidebarSettingsButton(page).click();
  await expect(page.getByTestId('settings-drawer')).toBeVisible();
  await loaded;
  await page.getByRole('tab', { name: 'Tests' }).click();
  const section = page.getByTestId('health-checks-settings-section');
  await section.getByRole('button', { expanded: false }).first().click();
}

/**
 * Does the edit and waits until the page has saved it. The tab saves a moment
 * after each change, so `carrying` picks the save this edit is in.
 */
async function saved(page: Page, carrying: string, edit: () => Promise<void>): Promise<void> {
  const put = page.waitForResponse(
    (r) =>
      r.request().method() === 'PUT' &&
      r.url().endsWith(PROBES) &&
      (r.request().postData() ?? '').includes(carrying),
  );
  await edit();
  expect((await put).status()).toBe(200);
}

/** The Authorization header the stored checks send when they run now. */
async function sentHeader(page: Page, kind: number): Promise<string | undefined> {
  authorization = undefined;
  // Running checks is limited per client, so every test is one of its own
  // (the daemon trusts this header, see playwright.config.ts).
  const { repeatEachIndex, workerIndex } = test.info();
  const run = await page.request.get('/api/v1/telemetry/probes/run', {
    headers: {
      'X-Forwarded-For': `198.18.${workerIndex}.${repeatEachIndex * KINDS.length + kind + 1}`,
    },
  });
  expect(run.status()).toBe(200);
  return authorization;
}

for (const { id, heading } of KINDS) {
  test(`a check of kind ${id} signs in, and keeps its credentials to itself`, async ({ page }) => {
    test.slow();
    await skipSetupWizard(page);
    await openTests(page);

    const row = page.getByTestId(`${id}-endpoint`).last();
    await page
      .getByText(heading, { exact: true })
      .locator('..')
      .getByRole('button', { name: '+ Add' })
      .click();
    await saved(page, '"authType":"basic"', async () => {
      await row.getByTestId(`${id}-address`).fill(`${base}/r4`);
      await row.getByTestId(`${id}-auth-type`).selectOption('basic');
    });
    await expect(row.getByTestId(`${id}-credentials`)).toHaveText('Credentials not set');

    await row.getByTestId(`${id}-username`).fill('reader');
    await row.getByTestId(`${id}-password`).fill('check-pass');
    await saved(page, '"credentials"', () => row.getByTestId(`${id}-save`).click());
    await expect(row.getByTestId(`${id}-credentials`)).toHaveText('Credentials set');
    expect(
      await sentHeader(
        page,
        KINDS.findIndex((kind) => kind.id === id),
      ),
    ).toBe(`Basic ${btoa('reader:check-pass')}`);

    await openTests(page);
    await expect(row.getByTestId(`${id}-credentials`)).toHaveText('Credentials set');
    const stored = await (await page.request.get(PROBES)).text();
    expect(stored).not.toContain('check-pass');
    expect(stored).not.toContain('reader');

    await saved(page, `${base}/r5`, () => row.getByTestId(`${id}-address`).fill(`${base}/r5`));
    await expect(row.getByTestId(`${id}-removed`)).toBeVisible();
    await expect(row.getByTestId(`${id}-credentials`)).toHaveText('Credentials not set');
    expect(
      await sentHeader(
        page,
        KINDS.findIndex((kind) => kind.id === id),
      ),
    ).toBeUndefined();

    await saved(page, '"credentials"', async () => {
      await row.getByTestId(`${id}-auth-type`).selectOption('bearer');
      await row.getByTestId(`${id}-bearerToken`).fill('t0ken');
      await row.getByTestId(`${id}-save`).click();
    });
    expect(
      await sentHeader(
        page,
        KINDS.findIndex((kind) => kind.id === id),
      ),
    ).toBe('Bearer t0ken');
    await saved(page, '"clearCredentials"', () => row.getByTestId(`${id}-clear`).click());
    await expect(row.getByTestId(`${id}-credentials`)).toHaveText('Credentials not set');
  });
}
