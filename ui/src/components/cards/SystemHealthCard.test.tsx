/**
 * #4315: a probe filled the disk its database lives on, and only the log said
 * so. The card now shows the database's size and says when its disk is low.
 */
import { act, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { api } from '../../api';
import '../../i18n';
import type { DataDisk, SystemHealthResponse } from '../../types/generated/system-health-response';
import { SystemHealthCard } from './SystemHealthCard';

function answer(dataDisk?: DataDisk): SystemHealthResponse {
  return {
    system: {
      cpuPercent: 10,
      memoryPercent: 20,
      memoryUsed: 1,
      memoryTotal: 5,
      diskPercent: 30,
      diskUsed: 3,
      diskTotal: 10,
      uptime: 60,
      loadAvg1: 0,
      loadAvg5: 0,
      loadAvg15: 0,
      goroutines: 1,
      processMemory: 1,
      hostname: 'probe',
      os: 'linux',
      arch: 'amd64',
      numCpu: 4,
    },
    application: { version: '0.0.0', uptime: 60 },
    services: { discoveryService: true, linkMonitor: true, sseHub: true },
    dataDisk,
  };
}

const GIB = 1024 ** 3;

describe('SystemHealthCard data disk', () => {
  afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
  });

  it('warns when the disk holding the database is low', async () => {
    vi.spyOn(api, 'get').mockResolvedValue(
      answer({ free: GIB, total: 24 * GIB, databaseBytes: 15 * GIB, low: true }),
    );
    render(<SystemHealthCard />);
    const notice = await screen.findByTestId('data-disk-low');
    expect(notice).toHaveTextContent(/1(\.0+)? GB free of 24(\.0+)? GB/);
    expect(screen.getByText(/^15(\.0+)? GB$/)).toBeInTheDocument();
  });

  it('says how much space the log of the database needs, until it has it', async () => {
    const disk = { free: 20 * GIB, total: 240 * GIB, databaseBytes: GIB, low: false };
    vi.useFakeTimers({ shouldAdvanceTime: true });
    vi.spyOn(api, 'get')
      .mockResolvedValueOnce(answer({ ...disk, logNeedsMb: 1234 }))
      .mockResolvedValue(answer(disk));
    render(<SystemHealthCard />);
    expect(await screen.findByTestId('log-needs-space')).toHaveTextContent(
      'At least 1234 MB more must be free',
    );
    expect(screen.queryByTestId('data-disk-low')).not.toBeInTheDocument();
    await act(() => vi.advanceTimersByTimeAsync(5000));
    expect(screen.queryByTestId('log-needs-space')).not.toBeInTheDocument();
  });

  it('shows only the size when there is room', async () => {
    vi.spyOn(api, 'get').mockResolvedValue(
      answer({ free: 20 * GIB, total: 24 * GIB, databaseBytes: GIB, low: false }),
    );
    render(<SystemHealthCard />);
    expect(await screen.findByText('Database')).toBeInTheDocument();
    expect(screen.queryByTestId('data-disk-low')).not.toBeInTheDocument();
  });
});
