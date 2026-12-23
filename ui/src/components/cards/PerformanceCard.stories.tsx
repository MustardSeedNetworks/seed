import type { Meta, StoryObj } from '@storybook/react-vite';
import { HttpResponse, http } from 'msw';
import type { JSX } from 'react';
import type { IperfResultResponse } from '../../types/generated/iperf-result-response';
import type { ServerStatus } from '../../types/generated/iperf-server-status';
import type { LatestJobResponse } from '../../types/generated/latest-job-response';
import type { SpeedtestResponse } from '../../types/generated/speedtest-response';
import { PerformanceCard } from './PerformanceCard';

/**
 * PerformanceCard displays internet speed testing (speedtest.net) and LAN speed testing (iperf3).
 *
 * Features:
 * - Speedtest.net integration with download/upload speeds, latency, and server info
 * - iPerf3 support for LAN testing with TCP and UDP protocols
 * - Real-time progress indicators during tests
 * - Visual speed gauges for speedtest results
 * - Detailed metrics including jitter and packet loss (iperf3 UDP)
 * - Server mode support for accepting iperf3 connections
 *
 * Note: SettingsProvider and I18nextProvider are provided by global decorators
 * in .storybook/preview.tsx.
 */
const meta: Meta<typeof PerformanceCard> = {
  title: 'Cards/PerformanceCard',
  component: PerformanceCard,
  parameters: {
    layout: 'centered',
  },
  tags: ['autodocs'],
  args: { loading: false, runSpeedtestEnabled: true, runIperfEnabled: true },
  decorators: [
    (StoryComponent: React.ComponentType): JSX.Element => (
      <div style={{ width: '400px', maxWidth: 'calc(100vw - 4rem)' }}>
        <StoryComponent />
      </div>
    ),
  ],
} satisfies Meta<typeof PerformanceCard>;

export default meta;
type Story = StoryObj<typeof meta>;

/** The last run of each kind, which the card shows until it runs again. */
function lastRuns(runs: { speedtest?: SpeedtestResponse; iperf?: IperfResultResponse }) {
  return http.get('*/api/v1/jobs/latest', ({ request }) => {
    const kind = new URL(request.url).searchParams.get('kind');
    const result = kind === 'speedtest' ? runs.speedtest : runs.iperf;
    if (!result) return HttpResponse.json({ job: null });
    return HttpResponse.json<LatestJobResponse>({
      job: { id: 'job-1', kind: kind ?? '', state: 'succeeded', progress: 100, result },
    });
  });
}

const iperfInstalled = http.get('*/api/v1/iperf/info', () =>
  HttpResponse.json({ installed: true, version: '3.17' }),
);

const speedtest: SpeedtestResponse = {
  download: 942.3,
  upload: 887.6,
  latency: 8,
  server: 'Example ISP',
  location: 'Denver, CO',
  host: 'speedtest.example.net:8080',
  distance: 12.4,
  timestamp: '2026-09-07T10:00:00Z',
  testDuration: 21,
};

const iperfTcp: IperfResultResponse = {
  bandwidth: 943.7,
  transfer: 1_179_648_000,
  retransmits: 12,
  jitter: 0,
  lostPackets: 0,
  lostPercent: 0,
  protocol: 'tcp',
  direction: 'download',
  duration: 10,
  server: '192.0.2.20',
  port: 5201,
  timestamp: '2026-09-07T10:00:00Z',
};

/** Nothing has run, and iperf3 is not installed. */
export const NoResults: Story = {};

export const SpeedtestSuccess: Story = {
  parameters: { msw: [lastRuns({ speedtest })] },
};

export const IperfTcp: Story = {
  parameters: { msw: [iperfInstalled, lastRuns({ iperf: iperfTcp })] },
};

/** UDP reports jitter and loss in place of retransmits. */
export const IperfUdp: Story = {
  parameters: {
    msw: [
      iperfInstalled,
      lastRuns({
        iperf: {
          ...iperfTcp,
          bandwidth: 94.8,
          protocol: 'udp',
          retransmits: 0,
          jitter: 0.42,
          lostPackets: 37,
          lostPercent: 0.45,
        },
      }),
    ],
  },
};

export const IperfBothWays: Story = {
  parameters: {
    msw: [
      iperfInstalled,
      lastRuns({
        iperf: {
          ...iperfTcp,
          direction: 'bidirectional',
          downloadBandwidth: 941.2,
          uploadBandwidth: 612.5,
          downloadTransfer: 1_176_502_272,
          uploadTransfer: 765_460_480,
        },
      }),
    ],
  },
};

export const IperfServerRunning: Story = {
  parameters: {
    msw: [
      iperfInstalled,
      http.get('*/api/v1/iperf/server/status', () =>
        HttpResponse.json<ServerStatus>({ running: true, port: 5201, pid: 4242 }),
      ),
    ],
  },
};
