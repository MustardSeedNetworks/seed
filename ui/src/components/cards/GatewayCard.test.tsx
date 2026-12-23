import { render, screen, within } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import i18n from '../../i18n';
import { formatTime } from '../../lib/format';
import { GatewayCard, type GatewayData } from './GatewayCard';

vi.mock('../../contexts/useSettings', () => ({
  useSettings: () => ({ thresholds: { gateway: { good: 20, warning: 50 } } }),
}));
vi.mock('./TelemetryTrend', () => ({ TelemetryTrend: () => null }));

const dualStack: GatewayData = {
  gateway: '192.168.1.1',
  reachable: true,
  sent: 10,
  received: 10,
  lossPercent: 0,
  minTime: 1.2,
  maxTime: 3.4,
  avgTime: 2.1,
  lastTime: 2,
  status: 'success',
  ipv6: {
    gateway: 'fe80::1',
    reachable: true,
    sent: 10,
    received: 10,
    lossPercent: 0,
    minTime: 1.5,
    maxTime: 3,
    avgTime: 2.2,
    lastTime: 2.1,
    status: 'success',
  },
};

beforeEach(async () => {
  await i18n.changeLanguage('en');
});

describe('GatewayCard', () => {
  it('names the card and shows the gateway address', () => {
    render(<GatewayCard data={dualStack} />);

    expect(screen.getByRole('heading', { name: 'Gateway', level: 2 })).toBeVisible();
    expect(screen.getByTestId('gateway-ip')).toHaveTextContent('192.168.1.1');
  });

  it('shows the minimum, average and maximum latency', () => {
    render(<GatewayCard data={dualStack} />);

    expect(screen.getByTestId('gateway-latency-min')).toHaveTextContent(formatTime(1.2));
    expect(screen.getByTestId('gateway-latency-avg')).toHaveTextContent(formatTime(2.1));
    expect(screen.getByTestId('gateway-latency-max')).toHaveTextContent(formatTime(3.4));
  });

  it('tells a reachable gateway from an unreachable one in the badge', () => {
    const { rerender } = render(<GatewayCard data={dualStack} />);
    const badge = screen.getByTestId('gateway-status-badge');
    expect(within(badge).getByRole('img')).toHaveAccessibleName('Status: success');

    rerender(<GatewayCard data={{ ...dualStack, reachable: false, status: 'error' }} />);

    expect(within(badge).getByRole('img')).toHaveAccessibleName('Status: error');
  });

  it('lists the IPv6 gateway beside the IPv4 one', () => {
    render(<GatewayCard data={dualStack} />);

    expect(within(screen.getByTestId('card')).getByText('fe80::1')).toBeVisible();
  });

  it('says so when no gateway was detected', () => {
    render(<GatewayCard data={null} />);

    expect(screen.queryByTestId('gateway-ip')).toBeNull();
    expect(screen.getByText(i18n.t('cards:gateway.noGateway'))).toBeVisible();
  });
});
