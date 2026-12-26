/**
 * Device software images (seed#3591, #3596, #3649): an admin uploads one,
 * stages it, and reloads a device onto it as a separate, warned step; only
 * devices that can take the image are offered; an operator only reads.
 */
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { useEffect } from 'react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { FileUpload } from '../../api/upload';
import type { DeviceConfigTarget } from '../../types/deviceConfigs';
import type { DeviceImage } from '../../types/deviceImages';
import type { JobResponse } from '../../types/generated/job-response';

const ready: DeviceConfigTarget = {
  id: 'dct-1',
  name: 'core-01',
  host: '10.44.10.1',
  port: 22,
  platform: 'cisco-ios',
  credentialsId: 'cred-backup',
  pushCredentialsId: 'cred-push',
  hostKeySha256: 'SHA256:pinned',
  updatedAt: '2026-10-15T10:00:00Z',
};
const targets: DeviceConfigTarget[] = [
  ready,
  { ...ready, id: 'dct-2', name: 'push-off', pushCredentialsId: undefined },
  { ...ready, id: 'dct-3', name: 'other-platform', platform: 'arista-eos' },
];
const image: DeviceImage = {
  id: 'dim-1',
  name: 'c9300.bin',
  platform: 'cisco-ios',
  size: 1024,
  sha256: 'ab',
  uploadedBy: 'kay',
  uploadedAt: '2026-12-20T10:00:00Z',
};

let isAdmin = true;
let images: DeviceImage[] = [];
const writes: { method: string; path: string; body?: unknown }[] = [];
let upload: { path: string; upload: FileUpload; finish: () => void } | null = null;
const listeners = new Set<(job: JobResponse) => void>();
const job: JobResponse = { id: 'job-1', kind: 'device-image-stage', state: 'queued', progress: 0 };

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
    return { status: 'connecting' };
  },
}));

vi.mock('../../api/client', async (importOriginal) => ({
  ...(await importOriginal<Record<string, unknown>>()),
  api: {
    get: async (): Promise<unknown> => ({ count: images.length, images }),
    post: async (path: string, body: unknown): Promise<JobResponse> => {
      writes.push({ method: 'POST', path, body });
      return job;
    },
    delete: async (path: string): Promise<void> => {
      writes.push({ method: 'DELETE', path });
      images = [];
    },
    upload: (path: string, sent: FileUpload): Promise<DeviceImage> =>
      new Promise((resolve) => {
        upload = { path, upload: sent, finish: () => resolve(image) };
      }),
  },
}));

const { DeviceImages } = await import('./DeviceImages');

function show(): void {
  render(
    <QueryClientProvider client={new QueryClient()}>
      <DeviceImages targets={targets} />
    </QueryClientProvider>,
  );
}

function endAs(ended: Partial<JobResponse>): void {
  act(() => {
    for (const listener of [...listeners]) {
      listener({ ...job, ...ended });
    }
  });
}

function end(result: unknown): void {
  endAs({ state: 'succeeded', result });
}

describe('DeviceImages', () => {
  beforeEach(() => {
    isAdmin = true;
    images = [image];
    writes.length = 0;
    upload = null;
  });

  it('uploads an image under its file name and shows how much is sent', async () => {
    const user = userEvent.setup();
    images = [];
    show();
    expect(await screen.findByText('No software images uploaded.')).toBeVisible();

    await user.click(screen.getByTestId('device-image-upload'));
    const file = new File(['x'], 'c9300.bin');
    await user.upload(screen.getByTestId('device-image-file'), file);
    expect(screen.getByTestId('device-image-name')).toHaveValue('c9300.bin');
    await user.type(screen.getByTestId('device-image-hash'), 'ab12');
    await user.click(screen.getByTestId('device-image-submit'));

    expect(upload?.path).toBe('/api/v1/device-images?name=c9300.bin&platform=cisco-ios&hash=ab12');
    expect(upload?.upload.file).toBe(file);
    act(() => upload?.upload.onProgress(0.42));
    expect(screen.getByText('42% sent')).toBeVisible();

    images = [image];
    await act(async () => upload?.finish());
    expect(await screen.findByTestId('device-image-dim-1')).toBeVisible();
    expect(screen.queryByTestId('device-image-file')).toBeNull();
  });

  it('stops an upload when its form is closed', async () => {
    const user = userEvent.setup();
    show();
    await user.click(screen.getByTestId('device-image-upload'));
    await user.upload(screen.getByTestId('device-image-file'), new File(['x'], 'a.bin'));
    await user.type(screen.getByTestId('device-image-hash'), 'ab');
    await user.click(screen.getByTestId('device-image-submit'));
    expect(upload?.upload.signal.aborted).toBe(false);

    await user.click(screen.getByRole('button', { name: 'Stop the upload' }));
    expect(upload?.upload.signal.aborted).toBe(true);
  });

  it('stages an image on a device that can take it, without a reload', async () => {
    const user = userEvent.setup();
    show();
    await user.click(await screen.findByTestId('device-image-stage-dim-1'));
    const options = [...screen.getByTestId<HTMLSelectElement>('device-image-target').options];
    expect(options.map((o) => o.text).filter((o) => o.includes('10.44'))).toEqual([
      'core-01 (10.44.10.1)',
    ]);
    await user.selectOptions(screen.getByTestId('device-image-target'), 'dct-1');
    await user.click(screen.getByTestId('device-image-step-submit'));

    expect(writes).toEqual([
      { method: 'POST', path: '/api/v1/device-images/dim-1/stage', body: { targetId: 'dct-1' } },
    ]);
    await waitFor(() => expect(screen.getByTestId('device-image-reload-dim-1')).toBeDisabled());
    end({ outcome: 'boot_set', runningVersion: '17.9.1' });
    expect(screen.getByTestId('device-image-stage-status')).toHaveTextContent(
      'The device has not been reloaded.',
    );
  });

  it.each([
    [{ outcome: 'verified', version: '17.12.1' }, 'core-01 came back on version 17.12.1.'],
    [{ outcome: 'unreachable' }, 'core-01 went down and has not answered again.'],
    [
      { outcome: 'refused', reason: 'unsaved changes' },
      'core-01 was not reloaded. Reason: unsaved changes.',
    ],
  ])('warns before a reload and reports %o', async (result, text) => {
    const user = userEvent.setup();
    show();
    await user.click(await screen.findByTestId('device-image-reload-dim-1'));
    expect(screen.getByText(/The device goes down/)).toBeVisible();
    expect(screen.getByTestId('device-image-step-submit')).toBeDisabled();
    await user.selectOptions(screen.getByTestId('device-image-target'), 'dct-1');
    await user.click(screen.getByTestId('device-image-step-submit'));
    expect(writes[0]?.path).toBe('/api/v1/device-images/dim-1/reload');

    await screen.findByText(/Reloading core-01/);
    end(result);
    expect(screen.getByTestId('device-image-reload-status')).toHaveTextContent(text);
  });

  it.each([
    ['stage', /Staging the image on core-01/],
    ['reload', /Reloading core-01/],
  ])('says that a %s that was stopped may have changed the device', async (step, running) => {
    const user = userEvent.setup();
    show();
    await user.click(await screen.findByTestId(`device-image-${step}-dim-1`));
    await user.selectOptions(screen.getByTestId('device-image-target'), 'dct-1');
    await user.click(screen.getByTestId('device-image-step-submit'));

    await screen.findByText(running);
    endAs({ state: 'cancelled' });
    expect(screen.getByText('The job was stopped before it ended.')).toBeVisible();
    expect(screen.getByText('The device may already have changed; check it.')).toBeVisible();
  });

  it('deletes an image after asking', async () => {
    const user = userEvent.setup();
    show();
    await user.click(await screen.findByTestId('device-image-delete-dim-1'));
    expect(writes).toEqual([]);
    await user.click(
      within(screen.getByTestId('confirm-dialog')).getByRole('button', { name: 'Delete' }),
    );
    expect(await screen.findByText('No software images uploaded.')).toBeVisible();
    expect(writes).toEqual([{ method: 'DELETE', path: '/api/v1/device-images/dim-1' }]);
  });

  it('shows an operator the images and no actions', async () => {
    isAdmin = false;
    show();
    expect(await screen.findByTestId('device-image-dim-1')).toBeVisible();
    for (const id of ['upload', 'stage-dim-1', 'reload-dim-1', 'delete-dim-1']) {
      expect(screen.queryByTestId(`device-image-${id}`)).toBeNull();
    }
  });
});
