import type { Meta, StoryObj } from '@storybook/react-vite';
import type { TelemetryHourPoint } from '../../types/generated/telemetry-history-response';
import { TelemetryTrendView } from './TelemetryTrend';

const points: TelemetryHourPoint[] = Array.from({ length: 24 }, (_, i) => ({
  bucket: new Date(Date.UTC(2026, 0, 1, i)).toISOString(),
  gatewayLatencyMs: 2 + (i % 5),
  gatewayLossPct: i === 17 ? 12 : 0,
  dnsQueryMs: 18 + ((i * 7) % 11),
  linkSamples: 60,
  linkDownSamples: i === 17 ? 2 : 0,
}));

const meta = {
  title: 'Cards/TelemetryTrend',
  component: TelemetryTrendView,
  args: { kind: 'gateway', points, threshold: 50 },
} satisfies Meta<typeof TelemetryTrendView>;

export default meta;
type Story = StoryObj<typeof meta>;

export const Gateway: Story = {};

export const Dns: Story = { args: { kind: 'dns', threshold: 200 } };

export const Link: Story = { args: { kind: 'link' } };

export const Collecting: Story = { args: { points: [] } };
