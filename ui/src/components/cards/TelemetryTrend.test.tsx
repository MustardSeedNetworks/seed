import { render, screen, within } from '@testing-library/react';
import { afterEach, describe, expect, it } from 'vitest';
import i18n from '../../i18n';
import type { TelemetryHourPoint } from '../../types/generated/telemetry-history-response';
import { TelemetryTrendView } from './TelemetryTrend';

function hour(i: number, p: Partial<TelemetryHourPoint> = {}): TelemetryHourPoint {
  return {
    bucket: new Date(Date.UTC(2026, 11, 8, i)).toISOString(),
    linkSamples: 60,
    linkDownSamples: 0,
    ...p,
  };
}

afterEach(async () => {
  await i18n.changeLanguage('en');
});

describe('TelemetryTrendView', () => {
  it('says it is collecting until two hours of a latency exist', () => {
    render(
      <TelemetryTrendView kind="gateway" points={[hour(0, { gatewayLatencyMs: 4 }), hour(1)]} />,
    );
    expect(screen.getByTestId('gateway-trend-collecting')).toBeInTheDocument();
    expect(screen.queryByTestId('gateway-trend')).not.toBeInTheDocument();
  });

  it('summarises the gateway latency in text and names the worst loss', () => {
    render(
      <TelemetryTrendView
        kind="gateway"
        points={[
          hour(0, { gatewayLatencyMs: 2, gatewayLossPct: 0 }),
          hour(1),
          hour(2, { gatewayLatencyMs: 10, gatewayLossPct: 20 }),
        ]}
      />,
    );
    expect(screen.getByTestId('gateway-trend-summary')).toHaveTextContent(
      'avg 6ms, worst hour 10ms',
    );
    expect(screen.getByTestId('gateway-trend-loss')).toHaveTextContent(
      'loss up to 20% in one hour',
    );
  });

  it('reads the DNS series, not the gateway one, and shows no loss line', () => {
    render(
      <TelemetryTrendView
        kind="dns"
        points={[
          hour(0, { gatewayLatencyMs: 900, gatewayLossPct: 50, dnsQueryMs: 20 }),
          hour(1, { gatewayLatencyMs: 900, dnsQueryMs: 40 }),
        ]}
      />,
    );
    expect(screen.getByTestId('dns-trend-summary')).toHaveTextContent('avg 30ms, worst hour 40ms');
    expect(screen.queryByTestId('dns-trend-loss')).not.toBeInTheDocument();
  });

  it('marks each hour the link went down and says what to check', () => {
    render(
      <TelemetryTrendView
        kind="link"
        points={[hour(0), hour(1, { linkDownSamples: 1 }), hour(2), hour(3, { linkSamples: 0 })]}
      />,
    );
    const trend = screen.getByTestId('link-trend');
    expect(within(trend).getAllByTestId('link-trend-up-hour')).toHaveLength(2);
    expect(within(trend).getAllByTestId('link-trend-down-hour')).toHaveLength(1);
    expect(screen.getByTestId('link-trend-summary')).toHaveTextContent(
      'Down in 1 of 3 hours, check the cable and the switch port log',
    );
  });

  it('says the link stayed up when no hour had a down sample', async () => {
    await i18n.changeLanguage('es');
    render(<TelemetryTrendView kind="link" points={[hour(0), hour(1)]} />);
    expect(screen.getByTestId('link-trend-summary')).toHaveTextContent(
      'Activo en las 2 horas muestreadas',
    );
  });

  it('says it is collecting when no link sample exists yet', () => {
    render(<TelemetryTrendView kind="link" points={[]} />);
    expect(screen.getByTestId('link-trend-collecting')).toBeInTheDocument();
  });
});
