/**
 * PerformanceCard runs its two tests as jobs (S6-3c): a run-all submits the
 * `speedtest` and `iperf` kinds, the job stream reports each end, and the
 * card shows the result or the failure with its next step. A viewer cannot
 * start jobs, so a run-all submits nothing and reports both tests over once
 * the run declares what it awaits, so the run settles instead of timing out.
 */

import { act, render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { useTestRunStore } from '../../stores/testRunStore';
import type { JobResponse } from '../../types/generated/job-response';

const role = vi.hoisted(() => ({ canWrite: true }));
vi.mock('../../contexts/RoleContext', () => ({
  useRole: () => ({ canWrite: role.canWrite }),
}));

const latest = vi.hoisted(() => ({ speedtest: null as unknown }));
vi.mock('../../api', () => ({
  api: {
    get: (path: string): Promise<unknown> => {
      if (path.endsWith('/iperf/info')) {
        return Promise.resolve({ installed: true, version: '3.17' });
      }
      if (path.includes('/jobs/latest?kind=speedtest')) {
        return Promise.resolve({ job: latest.speedtest });
      }
      if (path.includes('/jobs/latest')) {
        return Promise.resolve({ job: null });
      }
      return Promise.resolve({ running: false });
    },
    post: (): Promise<unknown> => Promise.resolve({ running: false }),
  },
}));

vi.mock('../../contexts/useSettings', () => ({
  useSettings: () => ({
    iperfSettings: {
      enableServer: false,
      serverPort: 5201,
      server: '10.0.0.9',
      port: 5201,
      protocol: 'tcp',
      direction: 'upload',
      duration: 5,
    },
  }),
}));

const jobs = vi.hoisted(() => ({
  submitJob: vi.fn<(req: { kind: string; params: unknown }) => Promise<JobResponse>>(),
  handlers: [] as ((job: JobResponse) => void)[],
}));
vi.mock('../../lib/jobsClient', () => ({
  submitJob: (req: { kind: string; params: unknown }) => jobs.submitJob(req),
  getJob: (id: string) => Promise.resolve({ id, kind: '', state: 'running', progress: 0 }),
  cancelJob: (id: string) => Promise.resolve({ id, kind: '', state: 'cancelled', progress: 0 }),
}));
vi.mock('../../hooks/useJobEvents', () => ({
  useJobEvents: (onJob: (job: JobResponse) => void) => {
    jobs.handlers.push(onJob);
    return { status: 'connecting' };
  },
}));

const { PerformanceCard } = await import('./PerformanceCard');

function emit(job: JobResponse): void {
  act(() => {
    for (const h of jobs.handlers) {
      h(job);
    }
  });
}

async function runAll(expected: string[]): Promise<void> {
  await act(async () => {
    useTestRunStore.getState().start();
    useTestRunStore.getState().awaitTests(expected);
    await Promise.resolve();
  });
}

beforeEach(() => {
  role.canWrite = true;
  latest.speedtest = null;
  jobs.handlers = [];
  jobs.submitJob.mockImplementation((req) =>
    Promise.resolve({ id: `${req.kind}-1`, kind: req.kind, state: 'running', progress: 0 }),
  );
  useTestRunStore.getState().reset();
});

afterEach(() => {
  jobs.submitJob.mockReset();
});

describe('PerformanceCard jobs', () => {
  it('runs both tests as jobs and shows each result as its job ends', async () => {
    render(<PerformanceCard />);
    await screen.findByText('3.17');
    await runAll(['speedtest', 'iperf']);
    await vi.waitFor(() => expect(jobs.submitJob).toHaveBeenCalledTimes(2));
    expect(jobs.submitJob.mock.calls.map(([r]) => r.kind).sort()).toEqual(['iperf', 'speedtest']);
    const iperfCall = jobs.submitJob.mock.calls.find(([r]) => r.kind === 'iperf');
    expect(iperfCall?.[0].params).toMatchObject({
      server: '10.0.0.9',
      protocol: 'tcp',
      parallel: 1,
    });
    expect(screen.getByTestId('speedtest-running')).toBeInTheDocument();

    emit({
      id: 'speedtest-1',
      kind: 'speedtest',
      state: 'succeeded',
      progress: 1,
      result: {
        download: 412.5,
        upload: 38.2,
        latency: 9,
        server: 's',
        location: 'Denver',
        host: 'h',
        distance: 10,
        timestamp: '2026-12-08T10:00:00Z',
        testDuration: 30,
      },
    });
    expect(screen.queryByTestId('speedtest-running')).not.toBeInTheDocument();
    expect(screen.getByText('Denver')).toBeInTheDocument();
    expect(useTestRunStore.getState().pending).toEqual(['iperf']);

    emit({
      id: 'iperf-1',
      kind: 'iperf',
      state: 'failed',
      progress: 0,
      error: 'An iperf3 test is already running.',
      errorCode: 'conflict',
      errorHint: 'Wait for it to finish; its result shows on the Performance card.',
    });
    const error = screen.getByTestId('iperf-action-error');
    expect(error).toHaveTextContent('An iperf3 test is already running.');
    expect(error).toHaveTextContent('Wait for it to finish');
    expect(useTestRunStore.getState().status).toBe('idle');
  });

  it('stops a running speed test and is ready for another, with no error', async () => {
    render(<PerformanceCard />);
    await screen.findByText('3.17');
    await runAll(['speedtest', 'iperf']);
    const stop = await screen.findByTestId('speedtest-stop');
    await vi.waitFor(() => expect(stop).toBeEnabled());
    await userEvent.click(stop);
    expect(screen.queryByTestId('speedtest-running')).not.toBeInTheDocument();
    expect(screen.queryByTestId('speedtest-action-error')).not.toBeInTheDocument();
    expect(screen.getByTestId('iperf-running')).toBeInTheDocument();
    expect(useTestRunStore.getState().pending).toEqual(['iperf']);
  });

  it('starts nothing for a viewer and settles the run', async () => {
    role.canWrite = false;
    render(<PerformanceCard />);
    await screen.findByText('3.17');
    await runAll(['speedtest', 'iperf']);
    expect(jobs.submitJob).not.toHaveBeenCalled();
    expect(useTestRunStore.getState().status).toBe('idle');
  });

  it('joins a run that began before the card appeared, once', async () => {
    await runAll(['speedtest', 'iperf']);
    const { unmount } = render(<PerformanceCard />);
    await vi.waitFor(() => expect(jobs.submitJob).toHaveBeenCalledTimes(2));
    expect(jobs.submitJob.mock.calls.map(([r]) => r.kind).sort()).toEqual(['iperf', 'speedtest']);

    unmount();
    render(<PerformanceCard />);
    await screen.findByText('3.17');
    expect(jobs.submitJob).toHaveBeenCalledTimes(2);
  });

  it('shows the live rate and phase while the speed test runs', async () => {
    render(<PerformanceCard />);
    await screen.findByText('3.17');
    await runAll(['speedtest', 'iperf']);
    await vi.waitFor(() => expect(jobs.submitJob).toHaveBeenCalledTimes(2));
    emit({
      id: 'speedtest-1',
      kind: 'speedtest',
      state: 'running',
      progress: 0.5,
      detail: { phase: 'testing_download', progress: 50, download: 287.4, upload: 0 },
    });
    expect(screen.getByTestId('speedtest-phase')).toHaveTextContent('Testing download...');
    expect(screen.getByTestId('speedtest-running')).toHaveTextContent('287.4');
    emit({
      id: 'iperf-1',
      kind: 'iperf',
      state: 'running',
      progress: 0.4,
      detail: { phase: 'testing', progress: 40 },
    });
    expect(screen.getByTestId('iperf-phase')).toHaveTextContent('Testing...');
  });

  it('shows no speed for a direction in which nothing arrived', async () => {
    render(<PerformanceCard />);
    await screen.findByText('3.17');
    await runAll(['speedtest', 'iperf']);
    await vi.waitFor(() => expect(jobs.submitJob).toHaveBeenCalledTimes(2));

    emit({
      id: 'iperf-1',
      kind: 'iperf',
      state: 'succeeded',
      progress: 1,
      result: {
        bandwidth: 94.2,
        downloadBandwidth: 94.2,
        transfer: 117.8,
        downloadTransfer: 117.8,
        retransmits: 0,
        jitter: 0,
        lostPackets: 0,
        lostPercent: 0,
        protocol: 'tcp',
        direction: 'bidirectional',
        duration: 10,
        server: '10.0.0.9',
        port: 5201,
        timestamp: '2026-12-26T10:00:00Z',
      },
    });

    expect(screen.getAllByText(/^94\.2/)).toHaveLength(1);
  });

  it('shows the last speed test on record before one runs', async () => {
    latest.speedtest = {
      id: 'old',
      kind: 'speedtest',
      state: 'succeeded',
      progress: 1,
      result: {
        download: 95.1,
        upload: 11.3,
        latency: 14,
        server: 's',
        location: 'Boulder',
        host: 'h',
        distance: 3,
        timestamp: '2026-12-08T09:00:00Z',
        testDuration: 30,
      },
    };
    render(<PerformanceCard />);
    expect(await screen.findByText('Boulder')).toBeInTheDocument();
  });

  it('tells a viewer the tests need the operator role', async () => {
    role.canWrite = false;
    render(<PerformanceCard />);
    expect(await screen.findByTestId('performance-operator-needed')).toHaveTextContent(
      'needs the operator role',
    );
  });
});
