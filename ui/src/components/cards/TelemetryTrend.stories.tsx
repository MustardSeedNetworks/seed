import type { Meta, StoryObj } from '@storybook/react-vite';
import { expect, within } from 'storybook/test';
import { atViewport, documentOverflow } from '../../test/storybook/layout';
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

/**
 * The trend is a row of summary text beside a sparkline, so on a phone it has
 * to wrap rather than push the card past the screen (#325).
 */
function expectFitsPhone(testId: string): Story['play'] {
  return async ({ canvasElement }) => {
    const trend = await within(canvasElement).findByTestId(testId);
    expect(
      trend.getBoundingClientRect().right,
      'the trend reaches past the screen',
    ).toBeLessThanOrEqual(window.innerWidth);
    expect(documentOverflow(), 'the page scrolls sideways').toBeLessThanOrEqual(0);
  };
}

export const GatewayAtPhoneWidth: Story = {
  ...atViewport(390, 844),
  play: expectFitsPhone('gateway-trend'),
};

export const DnsAtPhoneWidth: Story = {
  ...atViewport(390, 844),
  args: { kind: 'dns', threshold: 200 },
  play: expectFitsPhone('dns-trend'),
};

export const LinkAtPhoneWidth: Story = {
  ...atViewport(390, 844),
  args: { kind: 'link' },
  play: expectFitsPhone('link-trend'),
};
