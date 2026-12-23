import { act, renderHook } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError } from '../api/client';
import type { JobResponse } from '../types/generated/job-response';
import { useBoundedJob } from './useBoundedJob';

vi.mock('../lib/jobsClient', () => ({
  submitJob: vi.fn(),
  getJob: vi.fn(),
  cancelJob: vi.fn(),
}));

let jobEventCb: ((job: JobResponse) => void) | null = null;
vi.mock('./useJobEvents', () => ({
  useJobEvents: (cb: (job: JobResponse) => void) => {
    jobEventCb = cb;
    return { status: 'connecting' };
  },
}));

import { cancelJob, getJob, submitJob } from '../lib/jobsClient';
import { must } from '../test/must';

const queued: JobResponse = { id: 'j-1', kind: 'packet-capture', state: 'queued', progress: 0 };
const isResult = (value: unknown): value is { ok: true } => typeof value === 'object';

beforeEach(() => {
  vi.mocked(submitJob).mockReset().mockResolvedValue(queued);
  vi.mocked(getJob).mockReset().mockResolvedValue(queued);
  jobEventCb = null;
});

describe('useBoundedJob failures', () => {
  it('carries the failed job error, next step and code', async () => {
    const { result } = renderHook(() => useBoundedJob('packet-capture', isResult));
    await act(() => result.current.start({}));

    act(() => {
      must(jobEventCb)({
        ...queued,
        state: 'failed',
        error: 'open eth9: no such device',
        errorHint: 'Pick an interface from the list.',
        errorCode: 'interface_not_found',
      });
    });

    expect(result.current.state).toEqual({
      phase: 'failed',
      error: {
        message: 'open eth9: no such device',
        hint: 'Pick an interface from the list.',
        code: 'interface_not_found',
      },
    });
  });

  it('is idle again after a stop that leaves nothing, and failed when cancelled elsewhere', async () => {
    const cancelled: JobResponse = { ...queued, state: 'cancelled' };
    vi.mocked(cancelJob).mockResolvedValue({ ...queued, state: 'running' });
    const { result } = renderHook(() => useBoundedJob('speedtest', isResult));
    await act(() => result.current.start({}));
    await act(() => result.current.stop());
    act(() => must(jobEventCb)(cancelled));
    expect(result.current.state).toEqual({ phase: 'idle' });

    await act(() => result.current.start({}));
    act(() => must(jobEventCb)(cancelled));
    expect(result.current.state.phase).toBe('failed');
  });

  it('keeps what the stream said while an older reading was on its way', async () => {
    let answer: (job: JobResponse) => void = () => undefined;
    vi.mocked(getJob).mockReturnValue(
      new Promise((resolve) => {
        answer = resolve;
      }),
    );
    const { result } = renderHook(() => useBoundedJob('multicast-listen', isResult));
    let started: Promise<void> = Promise.resolve();
    await act(async () => {
      started = result.current.start({});
      await vi.waitFor(() => expect(getJob).toHaveBeenCalled());
    });
    const joined = { joined: true };
    act(() => must(jobEventCb)({ ...queued, state: 'running', detail: joined }));
    await act(async () => {
      answer({ ...queued, state: 'running' });
      await started;
    });

    expect(result.current.state).toEqual({ phase: 'running', jobId: 'j-1', detail: joined });
  });

  it('carries the API error when the start is refused', async () => {
    vi.mocked(submitJob).mockRejectedValue(
      new ApiError(
        403,
        { code: 'permission_denied', message: 'M', hint: 'H', requestId: 'R' },
        null,
      ),
    );
    const { result } = renderHook(() => useBoundedJob('packet-capture', isResult));
    await act(() => result.current.start({}));

    expect(result.current.state).toMatchObject({
      phase: 'failed',
      error: { message: 'M', hint: 'H', requestId: 'R' },
    });
  });
});
