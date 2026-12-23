import type { Meta, StoryObj } from '@storybook/react-vite';
import type { JSX } from 'react';
import { HealthCheckCard } from './HealthCheckCard';

/**
 * HealthCheckCard performs comprehensive health checks for remote services.
 *
 * Features:
 * - Multi-protocol testing: ICMP ping, TCP connect, UDP, HTTP/HTTPS
 * - Extended ping metrics: packet loss, jitter, min/max/avg latency
 * - HTTP timing breakdown: DNS, TCP, TLS, TTFB, download phases
 * - SSL/TLS certificate monitoring: expiry dates, days remaining, issuer info
 * - Per-phase latency thresholds with color-coded status
 * - Collapsible sections for each test type
 * - Visual timing bars for HTTP requests
 * - Status badges for quick health overview
 *
 * Note: SettingsProvider and I18nextProvider are provided by global decorators
 * in .storybook/preview.tsx.
 */
const meta: Meta<typeof HealthCheckCard> = {
  title: 'Cards/HealthCheckCard',
  component: HealthCheckCard,
  parameters: {
    layout: 'centered',
  },
  tags: ['autodocs'],
  decorators: [
    (StoryComponent: React.ComponentType): JSX.Element => (
      <div style={{ width: '420px', maxWidth: 'calc(100vw - 4rem)' }}>
        <StoryComponent />
      </div>
    ),
  ],
} satisfies Meta<typeof HealthCheckCard>;

export default meta;
type Story = StoryObj<typeof meta>;

/** Before the first run. The results, at each width, are in HealthCheckCardResults.stories.tsx. */
export const NotRunYet: Story = {};

export const Running: Story = { args: { loading: true } };
