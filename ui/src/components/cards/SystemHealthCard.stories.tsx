import type { Meta, StoryObj } from '@storybook/react-vite';
import { delay, HttpResponse, http } from 'msw';
import type { JSX } from 'react';
import type { Health, SystemHealthResponse } from '../../types/generated/system-health-response';
import { SystemHealthCard } from './SystemHealthCard';

const ROUTE = '*/api/v1/telemetry/system/health';

const healthy: Health = {
  cpuPercent: 25.5,
  memoryPercent: 45.2,
  memoryUsed: 4831838208,
  memoryTotal: 10737418240,
  diskPercent: 62.8,
  diskUsed: 314572800000,
  diskTotal: 500107862016,
  uptime: 432000,
  loadAvg1: 1.5,
  loadAvg5: 1.2,
  loadAvg15: 0.9,
  goroutines: 42,
  processMemory: 52428800,
  hostname: 'seed-server',
  os: 'linux',
  arch: 'amd64',
  numCpu: 4,
};

/** The route's answer around a host sample; the card reads only `system`. */
function reports(system: Health) {
  const response: SystemHealthResponse = {
    system,
    application: { version: '0.0.0', uptime: 3600 },
    services: { discoveryService: true, linkMonitor: true, sseHub: true },
  };
  return http.get(ROUTE, () => HttpResponse.json(response));
}

/**
 * SystemHealthCard monitors system resources and displays health metrics.
 *
 * Features:
 * - CPU usage percentage with visual progress bar
 * - Memory usage with used/total display
 * - Disk usage with used/total display
 * - Load averages (1, 5, 15 minute)
 * - System uptime in human-readable format
 * - Process memory usage for Seed itself
 * - Goroutine count for Go runtime monitoring
 * - System info: hostname, OS, architecture, CPU count
 * - Color-coded status bars: green (< 75%), yellow (75-90%), red (> 90%)
 *
 * This story demonstrates various system health states.
 */
const meta: Meta<typeof SystemHealthCard> = {
  title: 'Cards/SystemHealthCard',
  component: SystemHealthCard,
  parameters: {
    layout: 'centered',
    msw: [reports(healthy)],
  },
  tags: ['autodocs'],
  decorators: [
    (StoryComponent: React.ComponentType): JSX.Element => (
      <div style={{ width: '400px', maxWidth: 'calc(100vw - 4rem)' }}>
        <StoryComponent />
      </div>
    ),
  ],
} satisfies Meta<typeof SystemHealthCard>;

export default meta;
type Story = StoryObj<typeof meta>;

export const Healthy: Story = {};

/** Above 75 %: every bar is a warning. */
export const ModerateLoad: Story = {
  parameters: {
    msw: [
      reports({
        ...healthy,
        cpuPercent: 78.3,
        memoryPercent: 82.5,
        memoryUsed: 8858370048,
        diskPercent: 76.2,
        diskUsed: 381082240000,
        loadAvg1: 3.8,
        loadAvg5: 3.2,
        loadAvg15: 2.5,
      }),
    ],
  },
};

/** Above 90 %: every bar is an error. */
export const HighLoad: Story = {
  parameters: {
    msw: [
      reports({
        ...healthy,
        cpuPercent: 94.7,
        memoryPercent: 96.1,
        memoryUsed: 10316865536,
        diskPercent: 91.8,
        diskUsed: 459099120000,
        loadAvg1: 7.2,
        loadAvg5: 6.8,
        loadAvg15: 5.9,
      }),
    ],
  },
};

/** Minutes after a restart. */
export const RecentlyBooted: Story = {
  parameters: { msw: [reports({ ...healthy, uptime: 180 })] },
};

export const Loading: Story = {
  parameters: { msw: [http.get(ROUTE, () => delay('infinite'))] },
};
