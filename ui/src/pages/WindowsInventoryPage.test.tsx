/**
 * Windows inventory (seed#3515): an operator adds a host with a Windows login,
 * trusts its certificate, collects, and reads what it runs; a failed attempt
 * keeps the last inventory; a viewer only reads.
 */
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { useEffect } from 'react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { JobResponse } from '../types/generated/job-response';
import type { WMIInventoryResponse } from '../types/generated/wmi-inventory-response';
import type { WMITargetResponse } from '../types/generated/wmi-target-response';

const host: WMITargetResponse = {
  id: 'wmt-1',
  name: 'app-01',
  host: '192.0.2.10',
  port: 5986,
  credentialsId: 'cred-1',
  createdAt: '2026-12-20T10:00:00Z',
  updatedAt: '2026-12-20T10:00:00Z',
};
const inventory: WMIInventoryResponse = {
  targetId: 'wmt-1',
  collectedAt: '2026-12-20T10:00:00Z',
  inventory: {
    os: {
      caption: 'Windows Server 2025',
      version: '10.0',
      buildNumber: '26100',
      architecture: '64-bit',
    },
    system: { manufacturer: 'Dell', model: 'R660', domain: 'example.com', memoryBytes: 1024 ** 3 },
    firmware: { serialNumber: 'EX1', version: '2.3' },
    processors: [{ name: 'Xeon', cores: 12, logicalCores: 24 }],
    disks: [{ deviceId: 'C:', sizeBytes: 2 * 1024 ** 3, freeBytes: 1024 ** 3 }],
    adapters: [
      { description: 'X710', macAddress: '00:00:5E:00:53:10', ipAddresses: ['192.0.2.10'] },
    ],
    software: [{ name: '7-Zip', version: '24.09', vendor: 'Igor Pavlov' }],
  },
};

let hosts: WMITargetResponse[] = [];
let collected: WMIInventoryResponse | null = null;
let canWrite = true;
const writes: { method: string; path: string; body?: unknown }[] = [];
const listeners = new Set<(job: JobResponse) => void>();
const job: JobResponse = { id: 'job-1', kind: 'wmi-inventory', state: 'queued', progress: 0 };

vi.mock('../contexts/RoleContext', async (importOriginal) => ({
  ...(await importOriginal<Record<string, unknown>>()),
  useRole: () => ({ canWrite, isAdmin: false }),
}));

vi.mock('../contexts/LicenseContext', async (importOriginal) => ({
  ...(await importOriginal<Record<string, unknown>>()),
  useLicense: () => ({ hasFeature: () => true, loading: false }),
}));

vi.mock('../hooks/useJobEvents', () => ({
  useJobEvents: (listener: (job: JobResponse) => void) => {
    useEffect(() => {
      listeners.add(listener);
      return () => void listeners.delete(listener);
    }, [listener]);
    return { status: 'connecting' };
  },
}));

vi.mock('../api/client', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../api/client')>();
  return {
    ...actual,
    api: {
      get: async (path: string): Promise<unknown> => {
        if (path === '/api/v1/device-credentials') {
          return { count: 1, credentials: [{ id: 'ssh-1', name: 'Switches', kind: 'ssh' }] };
        }
        if (path.endsWith('/inventory')) {
          if (!collected) {
            throw new actual.ApiError(404, { code: 'not_found', message: 'none' }, null);
          }
          return collected;
        }
        return { count: hosts.length, targets: hosts };
      },
      post: async (path: string, body: unknown): Promise<unknown> => {
        writes.push({ method: 'POST', path, body });
        if (path === '/api/v1/device-credentials') {
          return { id: 'cred-1', name: 'Servers', kind: 'winrm' };
        }
        if (path === '/api/v1/wmi-targets') {
          hosts = [host];
          return host;
        }
        return job;
      },
      put: async (path: string, body: unknown): Promise<void> => {
        writes.push({ method: 'PUT', path, body });
      },
      delete: async (path: string): Promise<void> => {
        writes.push({ method: 'DELETE', path });
      },
    },
  };
});

const { WindowsInventoryPage } = await import('./WindowsInventoryPage');

function show(): void {
  render(
    <QueryClientProvider client={new QueryClient()}>
      <WindowsInventoryPage />
    </QueryClientProvider>,
  );
}

describe('WindowsInventoryPage', () => {
  beforeEach(() => {
    hosts = [host];
    collected = null;
    canWrite = true;
    writes.length = 0;
  });

  it('stores a Windows login with the first host, and never offers an SSH one', async () => {
    const user = userEvent.setup();
    hosts = [];
    show();
    await user.click(await screen.findByTestId('windows-host-add'));
    await user.type(screen.getByTestId('windows-host-name'), 'app-01');
    await user.type(screen.getByTestId('windows-host-address'), '192.0.2.10');
    // No Windows login is stored, so the form opens on storing one.
    await user.type(await screen.findByTestId('windows-host-login-name'), 'Servers');
    expect(screen.queryByText('Switches')).toBeNull();
    await user.type(screen.getByTestId('windows-host-login-user'), 'EXAMPLE\\seed');
    await user.type(screen.getByTestId('windows-host-login-password'), 'test-only');
    await user.click(screen.getByTestId('windows-host-save'));

    expect(await screen.findByTestId('windows-host-wmt-1')).toBeVisible();
    expect(writes.map((w) => w.body)).toEqual([
      { name: 'Servers', winrmUser: 'EXAMPLE\\seed', winrmPassword: 'test-only' },
      { name: 'app-01', host: '192.0.2.10', credentialsId: 'cred-1' },
    ]);
  });

  it('has the operator trust the certificate that was shown', async () => {
    const user = userEvent.setup();
    hosts = [{ ...host, lastStatus: 'cert_unconfirmed', pendingCertSha256: 'AB12' }];
    show();
    expect(await screen.findByTestId('windows-cert-pending')).toHaveTextContent('AB12');
    expect(screen.queryByTestId('windows-last-error')).toBeNull();

    await user.click(screen.getByTestId('windows-cert-confirm'));
    expect(writes).toEqual([
      {
        method: 'PUT',
        path: '/api/v1/wmi-targets/wmt-1/certificate',
        body: { fingerprint: 'AB12' },
      },
    ]);
  });

  it('collects from one host and shows what it runs when the job ends', async () => {
    const user = userEvent.setup();
    show();
    expect(await screen.findByText(/^No inventory collected/)).toBeVisible();
    await user.click(screen.getByTestId('windows-collect'));
    expect(writes).toEqual([
      { method: 'POST', path: '/api/v1/wmi-runs', body: { targetIds: ['wmt-1'] } },
    ]);
    await screen.findByTestId('windows-collect-status');

    collected = inventory;
    act(() => {
      for (const listener of [...listeners]) {
        listener({ ...job, state: 'succeeded', result: { results: [], succeeded: 1, failed: 0 } });
      }
    });
    const view = within(await screen.findByTestId('windows-inventory'));
    for (const text of ['Windows Server 2025, 64-bit', 'Dell R660', 'C:', 'X710', '7-Zip']) {
      expect(view.getByText(text)).toBeVisible();
    }
    expect(screen.getByTestId('windows-collect-status')).toHaveTextContent('1 succeeded, 0 failed');
  });

  it('says why the last attempt failed and keeps the inventory before it', async () => {
    hosts = [
      {
        ...host,
        lastStatus: 'auth_failed',
        lastError: 'the host refused the login',
        lastAttemptAt: '2026-12-21T10:00:00Z',
      },
    ];
    collected = inventory;
    show();
    expect(await screen.findByTestId('windows-last-error')).toHaveTextContent(
      'Sign-in failed. the host refused the login',
    );
    expect(await screen.findByTestId('windows-inventory')).toBeVisible();
  });

  it('removes a host only after asking', async () => {
    const user = userEvent.setup();
    show();
    await user.click(await screen.findByTestId('windows-host-remove'));
    expect(writes).toEqual([]);
    await user.click(
      within(screen.getByTestId('confirm-dialog')).getByRole('button', { name: 'Remove' }),
    );
    await waitFor(() =>
      expect(writes).toEqual([{ method: 'DELETE', path: '/api/v1/wmi-targets/wmt-1' }]),
    );
  });

  it('lets a viewer read and change nothing', async () => {
    canWrite = false;
    hosts = [{ ...host, certSha256: 'AB12' }];
    collected = inventory;
    show();
    expect(await screen.findByTestId('windows-inventory')).toBeVisible();
    expect(screen.getByTestId('windows-cert-pinned')).toBeVisible();
    for (const id of [
      'windows-host-add',
      'windows-collect-all',
      'windows-collect',
      'windows-host-edit',
      'windows-host-remove',
      'windows-cert-forget',
    ]) {
      expect(screen.queryByTestId(id)).toBeNull();
    }
  });
});
