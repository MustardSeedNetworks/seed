/**
 * Configuration push (seed#3570): an admin turns it on with a login that is
 * not the backup's, plans a change, reads its diff and applies exactly that
 * diff; an operator only reads, and an expired plan cannot be applied.
 */
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { useEffect } from 'react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { DeviceConfigTarget, PushPlan } from '../../types/deviceConfigs';
import type { JobResponse } from '../../types/generated/job-response';

const target: DeviceConfigTarget = {
  id: 'dct-00000000000a',
  name: 'core-01',
  host: '10.44.10.1',
  port: 22,
  platform: 'cisco-ios',
  credentialsId: 'cred-backup',
  pushCredentialsId: 'cred-push',
  hostKeySha256: 'SHA256:pinned',
  updatedAt: '2026-10-15T10:00:00Z',
};

let isAdmin = true;
let plans: PushPlan[] = [];
let job: JobResponse;
let streamOpen = false;
const writes: { method: string; path: string; body?: unknown }[] = [];
const listeners = new Set<(job: JobResponse) => void>();

vi.mock('../../contexts/RoleContext', async (importOriginal) => ({
  ...(await importOriginal<Record<string, unknown>>()),
  useRole: () => ({ canWrite: true, isAdmin, role: isAdmin ? 'admin' : 'operator' }),
}));

vi.mock('../../hooks/useJobEvents', () => ({
  useJobEvents: (listener: (job: JobResponse) => void) => {
    useEffect(() => {
      listeners.add(listener);
      return () => void listeners.delete(listener);
    }, [listener]);
    return { status: streamOpen ? 'open' : 'connecting' };
  },
}));

vi.mock('../../api/client', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../api/client')>();
  const write =
    (method: string, answer: () => unknown) =>
    async (path: string, body?: unknown): Promise<unknown> => {
      writes.push({ method, path, ...(body === undefined ? {} : { body }) });
      return answer();
    };
  return {
    ...actual,
    api: {
      get: async (path: string): Promise<unknown> => {
        if (path.startsWith('/api/v1/device-config-pushes?')) {
          return { count: plans.length, plans };
        }
        if (path.startsWith('/api/v1/device-config-pushes/')) {
          return {
            ...plans.find((p) => path.endsWith(p.id)),
            diff: '@@ -1 +1 @@\n-ntp a\n+ntp b\n',
          };
        }
        if (path === '/api/v1/device-credentials') {
          return {
            count: 2,
            credentials: [
              { id: 'cred-backup', name: 'Backup', kind: 'ssh', sshUser: 'ro' },
              { id: 'cred-push', name: 'Changes', kind: 'ssh', sshUser: 'rw' },
            ],
          };
        }
        return job;
      },
      post: write('POST', () => ({ ...job, state: 'queued' })),
      put: write('PUT', () => undefined),
      delete: write('DELETE', () => undefined),
    },
  };
});

const { ConfigPush } = await import('./ConfigPush');

function plan(overrides: Partial<PushPlan> = {}): PushPlan {
  return {
    id: 'dcp-000000000001',
    targetId: target.id,
    createdBy: 'kay',
    createdAt: new Date().toISOString(),
    expiresAt: new Date(Date.now() + 15 * 60_000).toISOString(),
    mode: 'merge',
    diffSource: 'predicted',
    diffSha256: 'hash-of-the-diff',
    added: 1,
    removed: 1,
    ...overrides,
  };
}

const onTargetChanged = vi.fn();
const onBackedUp = vi.fn();

function show(shown: DeviceConfigTarget = target): void {
  render(
    <QueryClientProvider client={new QueryClient()}>
      <ConfigPush target={shown} onTargetChanged={onTargetChanged} onBackedUp={onBackedUp} />
    </QueryClientProvider>,
  );
}

function end(result: unknown): void {
  act(() => {
    for (const listener of listeners) {
      listener({ ...job, state: 'succeeded', result });
    }
  });
}

describe('ConfigPush', () => {
  beforeEach(() => {
    isAdmin = true;
    streamOpen = false;
    plans = [];
    job = { id: 'job-1', kind: 'device-config-push-plan', state: 'running', progress: 0 };
    writes.length = 0;
    vi.clearAllMocks();
  });

  it('turns pushing on with any login but the backup one', async () => {
    const user = userEvent.setup();
    show({ ...target, pushCredentialsId: undefined });

    await user.click(screen.getByTestId('config-push-on'));
    const select = await screen.findByTestId('config-push-credential');
    await waitFor(() => expect(select).toBeEnabled());
    expect(screen.queryByRole('option', { name: 'Backup (ro)' })).toBeNull();
    await user.selectOptions(select, 'Changes (rw)');
    await user.click(screen.getByTestId('config-push-login-save'));

    await waitFor(() => expect(onTargetChanged).toHaveBeenCalled());
    expect(writes).toEqual([
      {
        method: 'PUT',
        path: `/api/v1/device-config-targets/${target.id}/push`,
        body: { credentialsId: 'cred-push' },
      },
    ]);
  });

  it('plans a change, shows its predicted diff and applies that diff', async () => {
    const user = userEvent.setup();
    show();

    await user.click(screen.getByTestId('config-push-plan'));
    await user.type(screen.getByTestId('config-push-candidate'), 'ntp b');
    await user.click(screen.getByTestId('config-push-plan-submit'));
    expect(await screen.findByTestId('config-push-plan-status')).toHaveTextContent('Planning');
    expect(writes).toEqual([
      {
        method: 'POST',
        path: '/api/v1/device-config-pushes',
        body: { targetId: target.id, mode: 'merge', candidate: 'ntp b' },
      },
    ]);

    plans = [plan()];
    end({ outcome: 'ready', planId: plans[0]?.id });
    expect(await screen.findByTestId('config-push-source')).toHaveTextContent('Predicted by Seed');
    expect(screen.getByTestId('config-diff')).toHaveTextContent('+ntp b');
    expect(onBackedUp).toHaveBeenCalledTimes(1);

    await user.click(screen.getByTestId('config-push-apply'));
    // Applying changes the device, so it asks first and sends nothing until then.
    expect(writes).toHaveLength(1);
    await user.click(
      within(screen.getByTestId('confirm-dialog')).getByRole('button', {
        name: 'Apply to the device',
      }),
    );
    expect(writes[1]).toEqual({
      method: 'POST',
      path: '/api/v1/device-config-pushes/dcp-000000000001/apply',
      body: { planSha256: 'hash-of-the-diff' },
    });

    plans = [plan({ appliedAt: new Date().toISOString(), applyOutcome: 'rolled_back' })];
    end({ outcome: 'rolled_back', reason: 'login refused' });
    expect(await screen.findByTestId('config-push-apply-status')).toHaveTextContent(
      'The change was undone. Reason: login refused.',
    );
    await waitFor(() => expect(screen.queryByTestId('config-push-apply')).toBeNull());
    expect(screen.getByText('Rolled back')).toBeVisible();
  });

  it('says why a change cannot be planned, even when the job ended before the page listened', async () => {
    const user = userEvent.setup();
    streamOpen = true;
    job = { ...job, state: 'succeeded', result: { outcome: 'refused', reason: 'no banner' } };
    show();

    await user.click(screen.getByTestId('config-push-plan'));
    await user.type(screen.getByTestId('config-push-candidate'), 'x');
    await user.click(screen.getByTestId('config-push-plan-submit'));

    expect(await screen.findByText('This change cannot be planned: no banner.')).toBeVisible();
  });

  it('says that a plan was stopped, which leaves the device alone', async () => {
    const user = userEvent.setup();
    streamOpen = true;
    job = { ...job, state: 'cancelled' };
    show();

    await user.click(screen.getByTestId('config-push-plan'));
    await user.type(screen.getByTestId('config-push-candidate'), 'x');
    await user.click(screen.getByTestId('config-push-plan-submit'));

    expect(await screen.findByText('The job was stopped before it ended.')).toBeVisible();
    expect(screen.queryByText(/may already have changed/)).toBeNull();
  });

  it('says that an apply that was stopped may have changed the device', async () => {
    const user = userEvent.setup();
    streamOpen = true;
    plans = [plan()];
    job = { ...job, state: 'cancelled' };
    show();

    await user.click(await screen.findByTestId('config-push-plan-dcp-000000000001'));
    await user.click(await screen.findByTestId('config-push-apply'));
    await user.click(
      within(screen.getByTestId('confirm-dialog')).getByRole('button', {
        name: 'Apply to the device',
      }),
    );

    expect(await screen.findByText('The device may already have changed; check it.')).toBeVisible();
  });

  it('does not offer to apply an expired plan', async () => {
    const user = userEvent.setup();
    plans = [plan({ expiresAt: new Date(Date.now() - 1000).toISOString() })];
    show();

    await user.click(await screen.findByTestId('config-push-plan-dcp-000000000001'));

    expect(await screen.findByTestId('config-push-expired')).toBeVisible();
    expect(screen.getByTestId('config-push-apply')).toBeDisabled();
  });

  it('lets an operator read plans but not make or apply them', async () => {
    const user = userEvent.setup();
    isAdmin = false;
    plans = [plan()];
    show();

    await user.click(await screen.findByTestId('config-push-plan-dcp-000000000001'));

    expect(await screen.findByTestId('config-diff')).toBeVisible();
    for (const id of ['config-push-plan', 'config-push-off', 'config-push-apply']) {
      expect(screen.queryByTestId(id)).toBeNull();
    }
  });

  it('waits for a trusted host key, and never offers NX-OS', () => {
    show({ ...target, hostKeySha256: undefined });
    expect(screen.getByTestId('config-push-plan')).toBeDisabled();
    expect(screen.getByTestId('config-push-state')).toHaveTextContent("Trust the device's SSH");

    show({ ...target, platform: 'cisco-nxos' });
    expect(screen.getByTestId('config-push-unsupported')).toBeVisible();
  });
});
