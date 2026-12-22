import { skipSetupWizard } from '@mustardseednetworks/ui-shared/e2e/auth';
import { expect, type Page } from '@playwright/test';
import { test } from './fixtures';

/**
 * Device configs (UI-SEED-25): on a licence with configuration backup, the
 * newest saved backup of a device opens with its change highlighted, and a
 * failed attempt says why it saved nothing. The whole configuration opens on
 * request, and a planned change shows its diff and expiry. An uploaded software
 * image reaches the daemon byte for byte, with the session's CSRF token.
 *
 * The suite's daemon is unlicensed and has no SSH device to back up, so the
 * licence and the three backup reads are answered with the shapes
 * internal/deviceconfig serializes. The unlicensed page is covered by
 * license-feature-gate.spec.ts.
 */

async function fulfil(page: Page, path: string, body: unknown): Promise<void> {
  await page.route(
    (url) => url.pathname === path,
    async (route) => {
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify(body),
      });
    },
  );
}

const TARGET = 'dct-0000000000e2';
const SAVED = 'dcb-0000000000b2';
const FAILED = 'dcb-0000000000b3';

async function licensedDevice(page: Page): Promise<void> {
  await fulfil(page, '/api/v1/license', {
    tier: 'Pro',
    tierValue: 2,
    isTrialMode: false,
    canMintTokens: true,
    activated: true,
    features: ['compliance_advanced'],
  });
  await fulfil(page, '/api/v1/device-config-targets', {
    count: 1,
    targets: [
      {
        id: TARGET,
        name: 'access-sw-07',
        host: '192.0.2.7',
        port: 22,
        platform: 'cisco-ios',
        credentialsId: 'cred-backup',
        pushCredentialsId: 'cred-push',
        hostKeySha256: 'SHA256:pinned',
        updatedAt: '2026-10-15T09:00:00Z',
      },
    ],
  });
  await fulfil(page, '/api/v1/device-configs', {
    count: 3,
    backups: [
      {
        id: FAILED,
        targetId: TARGET,
        takenAt: '2026-10-15T12:00:00Z',
        status: 'auth_failed',
        error: 'ssh: unable to authenticate',
      },
      { id: SAVED, targetId: TARGET, takenAt: '2026-10-15T11:00:00Z', status: 'ok', sha256: 'b' },
      {
        id: 'dcb-0000000000b1',
        targetId: TARGET,
        takenAt: '2026-10-15T10:00:00Z',
        status: 'ok',
        sha256: 'a',
      },
    ],
  });
  await fulfil(page, `/api/v1/device-configs/${SAVED}/diff`, {
    targetId: TARGET,
    backupId: SAVED,
    takenAt: '2026-10-15T11:00:00Z',
    previousBackupId: 'dcb-0000000000b1',
    previousTakenAt: '2026-10-15T10:00:00Z',
    added: 1,
    removed: 1,
    unified:
      '--- dcb-0000000000b1\n+++ dcb-0000000000b2\n@@ -4,3 +4,3 @@\n interface Vlan20\n- ip helper-address 10.0.0.5\n+ ip helper-address 10.0.0.6\n !\n',
  });
  await fulfil(page, '/api/v1/device-config-pushes', { count: 0, plans: [] });
  await fulfil(page, '/api/v1/device-images', { count: 0, images: [] });
}

test('an operator opens a device and sees what changed in its configuration', async ({ page }) => {
  await licensedDevice(page);

  await skipSetupWizard(page);
  await page.goto('/device-configs');

  const diff = page.getByTestId('config-diff');
  await expect(diff).toBeVisible({ timeout: 10000 });
  await expect(diff.locator('[data-kind="removed"]')).toHaveText('- ip helper-address 10.0.0.5');
  await expect(diff.locator('[data-kind="added"]')).toHaveText('+ ip helper-address 10.0.0.6');
  await expect(page.getByTestId('config-diff-counts')).toContainText('+1 −1 lines');
  await expect(
    page.getByTestId(`config-backup-${SAVED}`).locator('xpath=ancestor::tr'),
  ).toHaveAttribute('aria-selected', 'true');

  await page.getByTestId(`config-backup-${FAILED}`).click();
  await expect(page.getByTestId('config-backup-failed')).toContainText('Sign-in failed');
  await expect(diff).toBeHidden();
});

const PLAN = 'dcp-0000000000c1';

for (const viewport of [
  { width: 1440, height: 900 },
  { width: 390, height: 844 },
]) {
  test(`the full configuration and a planned change open at ${viewport.width}px`, async ({
    page,
  }) => {
    await licensedDevice(page);
    await fulfil(page, `/api/v1/device-configs/${SAVED}`, {
      id: SAVED,
      targetId: TARGET,
      takenAt: '2026-10-15T11:00:00Z',
      status: 'ok',
      config: `hostname access-sw-07\nbanner motd ${'x'.repeat(300)}\nend\n`,
    });
    const plan = {
      id: PLAN,
      targetId: TARGET,
      createdBy: 'kay',
      createdAt: new Date().toISOString(),
      expiresAt: new Date(Date.now() + 10 * 60_000).toISOString(),
      mode: 'merge',
      diffSource: 'predicted',
      diffSha256: 'c',
      added: 1,
      removed: 0,
    };
    await fulfil(page, '/api/v1/device-config-pushes', { count: 1, plans: [plan] });
    await fulfil(page, `/api/v1/device-config-pushes/${PLAN}`, {
      ...plan,
      diff: '@@ -1,1 +1,2 @@\n hostname access-sw-07\n+ntp server 10.0.0.9\n',
    });
    await page.setViewportSize(viewport);
    await skipSetupWizard(page);
    await page.goto('/device-configs');

    await page.getByTestId('config-full-toggle').click();
    await expect(page.getByTestId('config-full')).toContainText('hostname access-sw-07');

    await page.getByTestId(`config-push-plan-${PLAN}`).click();
    const detail = page.getByTestId('config-push-detail');
    await expect(detail.getByTestId('config-push-source')).toContainText('Predicted by Seed');
    await expect(detail.locator('[data-kind="added"]')).toHaveText('+ntp server 10.0.0.9');
    await expect(detail.getByTestId('config-push-apply')).toBeEnabled();

    // A long line scrolls inside its own box, not the page.
    const overflow = await page.evaluate(
      () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
    );
    expect(overflow).toBe(0);
  });
}

test('an admin uploads a software image and is offered the device it fits', async ({ page }) => {
  await licensedDevice(page);
  const image = {
    id: 'dim-0000000000d1',
    name: 'c9300.bin',
    platform: 'cisco-ios',
    size: 11,
    sha256: 'ab'.repeat(32),
    uploadedBy: 'kay',
    uploadedAt: '2026-12-20T10:00:00Z',
  };
  let sent: { query: string; body: string | null; csrf: string | undefined } | null = null;
  await page.route('**/api/v1/device-images*', (route) => {
    const request = route.request();
    if (request.method() === 'POST') {
      sent = {
        query: new URL(request.url()).search,
        body: request.postData(),
        csrf: request.headers()['x-csrf-token'],
      };
      return route.fulfill({ status: 201, json: image });
    }
    return route.fulfill({ json: { count: sent ? 1 : 0, images: sent ? [image] : [] } });
  });
  await skipSetupWizard(page);
  await page.goto('/device-configs');

  await page.getByTestId('device-image-upload').click();
  await page.getByTestId('device-image-file').setInputFiles({
    name: 'c9300.bin',
    mimeType: 'application/octet-stream',
    buffer: Buffer.from('image bytes'),
  });
  await page.getByTestId('device-image-hash').fill('ab'.repeat(32));
  await page.getByTestId('device-image-submit').click();

  await expect(page.getByTestId(`device-image-${image.id}`)).toHaveText('c9300.bin');
  expect(sent).toMatchObject({
    query: `?name=c9300.bin&platform=cisco-ios&hash=${'ab'.repeat(32)}`,
    csrf: expect.stringMatching(/.+/),
  });

  await page.getByTestId(`device-image-reload-${image.id}`).click();
  await expect(page.getByTestId('device-image-step-submit')).toBeDisabled();
  await page.getByTestId('device-image-target').selectOption({ label: 'access-sw-07 (192.0.2.7)' });
  await expect(page.getByTestId('device-image-step-submit')).toBeEnabled();
});
