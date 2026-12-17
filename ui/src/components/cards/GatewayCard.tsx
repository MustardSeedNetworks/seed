/**
 * GatewayCard Component
 *
 * Purpose: Monitors network gateway (default router) reachability via ping (ICMP).
 * Displays packet loss, latency statistics, and connection stability.
 *
 * Key Features:
 * - IPv4 and IPv6 gateway monitoring (dual-stack support)
 * - Latency statistics: min/max/avg time and last packet latency
 * - Packet loss percentage with color-coded status
 * - Latency thresholds from settings (warning/critical levels)
 * - Status derivation based on packet loss and latency
 * - Separate sections for IPv4 and IPv6 results (if available)
 *
 * Usage:
 * ```typescript
 * <GatewayCard
 *   data={gatewayData}
 *   loading={isPinging}
 * />
 * ```
 *
 * Dependencies: Card UI components, StatusBadge, useSettings hook, Router icon, theme utilities
 * State: Uses SettingsContext for threshold configuration, receives data from parent
 */

import {
  Card,
  CardDivider,
  CardRow,
  type CardStatus,
  CardValue,
} from '@mustardseednetworks/ui-shared/Card';
import { StatusIndicator } from '@mustardseednetworks/ui-shared/StatusPill';
import { useTranslation } from 'react-i18next';
import { useSettings } from '../../contexts/useSettings';
import { useCardStatusLabel } from '../../hooks/useCardStatusLabel';
import { formatTime, isValidNumber } from '../../lib/format';
import { cn, icon as iconTokens, layout, spacing, status as statusColor } from '../../styles/theme';
import { Router } from '../ui/Icons';
import { TelemetryTrend } from './TelemetryTrend';

export interface GatewayData {
  gateway: string;
  reachable: boolean;
  sent: number;
  received: number;
  lossPercent: number;
  minTime: number;
  maxTime: number;
  avgTime: number;
  lastTime: number;
  status: string;
  ipv6?: GatewayData;
}

interface GatewayCardProps {
  data: GatewayData | null;
  loading?: boolean;
}

function getLatencyStatus(
  value: number | undefined | null,
  thresholds: { warning: number; critical: number },
): CardStatus {
  if (!isValidNumber(value)) {
    return 'unknown';
  }
  if (value >= thresholds.critical) {
    return 'error';
  }
  if (value >= thresholds.warning) {
    return 'warning';
  }
  return 'success';
}

export function GatewayCard({ data, loading }: GatewayCardProps) {
  const { t: tr } = useTranslation('cards');
  const labelFor = useCardStatusLabel();
  const { thresholds } = useSettings();
  // Map context ThresholdPair (good/warning) to card format (warning/critical)
  // Use defaults if thresholds not yet loaded
  const th = {
    warning: thresholds?.gateway?.good ?? 20,
    critical: thresholds?.gateway?.warning ?? 50,
  };

  const getLatencyClassName = (time: number): string => {
    const status = getLatencyStatus(time, th);
    if (status === 'success') {
      return statusColor.text.success;
    }
    if (status === 'warning') {
      return statusColor.text.warning;
    }
    return statusColor.text.error;
  };

  const getPacketLossStatus = (lossPercent: number): 'success' | 'warning' | 'error' => {
    if (lossPercent === 0) {
      return 'success';
    }
    if (lossPercent < 50) {
      return 'warning';
    }
    return 'error';
  };

  if (loading) {
    return (
      <Card
        title={tr('gateway.title')}
        icon={<Router className={iconTokens.size.md} />}
        status="loading"
        statusLabel={labelFor('loading')}
        data-testid="card"
      >
        <CardValue value={tr('gateway.pinging')} size="lg" />
      </Card>
    );
  }

  // Check if no gateways detected (neither IPv4 nor IPv6)
  const hasIpv4Gateway = data?.gateway;
  const hasIpv6Gateway = data?.ipv6?.gateway;

  if (!(data && (hasIpv4Gateway || hasIpv6Gateway))) {
    return (
      <Card
        title={tr('gateway.title')}
        icon={<Router className={iconTokens.size.md} />}
        status="unknown"
        statusLabel={labelFor('unknown')}
        data-testid="card"
      >
        <CardValue value={tr('gateway.noGateway')} size="md" />
        <p className={cn('caption', spacing.margin.top.tight)}>{tr('gateway.unableToDetect')}</p>
      </Card>
    );
  }

  // Map API status to card status
  let status: CardStatus;
  switch (data.status) {
    case 'success':
      status = 'success';
      break;
    case 'warning':
      status = 'warning';
      break;
    case 'error':
      status = 'error';
      break;
    default:
      status = data.reachable ? getLatencyStatus(data.avgTime, th) : 'error';
  }

  return (
    <Card
      title={tr('gateway.title')}
      icon={<Router className={iconTokens.size.md} />}
      status={status}
      statusLabel={labelFor(status)}
      data-testid="card"
    >
      <div className={layout.flex.between}>
        <span data-testid="gateway-ip">
          <CardValue value={data.gateway} size="lg" />
        </span>
        <span data-testid="gateway-status-badge">
          <StatusIndicator
            tone={data.reachable ? 'success' : 'error'}
            label={labelFor(data.reachable ? 'success' : 'error')}
          />
        </span>
      </div>
      <CardDivider />
      {/* Latency stats */}
      <div className={cn('grid grid-cols-3', spacing.gap.compact, spacing.margin.bottom.inline)}>
        <div className="text-center" data-testid="gateway-latency-min">
          <p className="caption">{tr('gateway.min')}</p>
          <p
            className={cn(
              'body-small font-medium',
              data.minTime > 0 ? getLatencyClassName(data.minTime) : 'text-text-muted',
            )}
          >
            {data.minTime > 0 ? formatTime(data.minTime) : '-'}
          </p>
        </div>
        <div className="text-center" data-testid="gateway-latency-avg">
          <p className="caption">{tr('gateway.avg')}</p>
          <p
            className={cn(
              'body-small font-medium',
              data.avgTime > 0 ? getLatencyClassName(data.avgTime) : 'text-text-muted',
            )}
          >
            {data.avgTime > 0 ? formatTime(data.avgTime) : '-'}
          </p>
        </div>
        <div className="text-center" data-testid="gateway-latency-max">
          <p className="caption">{tr('gateway.max')}</p>
          <p
            className={cn(
              'body-small font-medium',
              data.maxTime > 0 ? getLatencyClassName(data.maxTime) : 'text-text-muted',
            )}
          >
            {data.maxTime > 0 ? formatTime(data.maxTime) : '-'}
          </p>
        </div>
      </div>
      <CardRow
        label={tr('gateway.packets')}
        value={`${data.received}/${data.sent}`}
        status={getPacketLossStatus(data.lossPercent)}
      />
      {data.lossPercent > 0 && (
        <CardRow
          label={tr('gateway.packetLoss')}
          value={`${Math.round(data.lossPercent)}%`}
          status={data.lossPercent >= 50 ? 'error' : 'warning'}
        />
      )}
      <TelemetryTrend kind="gateway" threshold={th.critical} />
      {/* IPv6 Gateway Section */}
      {data.ipv6?.gateway ? (
        <>
          <CardDivider />
          <p className={cn('caption', spacing.margin.bottom.tight, 'font-medium')}>
            {tr('gateway.ipv6Gateway')}
          </p>
          <CardValue value={data.ipv6.gateway} size="md" />
          <p className={cn('caption', spacing.margin.bottom.inline)}>
            {data.ipv6.reachable ? tr('gateway.reachable') : tr('gateway.unreachable')}
          </p>
          <div
            className={cn('grid grid-cols-3', spacing.gap.compact, spacing.margin.bottom.inline)}
          >
            <div className="text-center">
              <p className="caption">{tr('gateway.min')}</p>
              <p
                className={cn(
                  'body-small font-medium',
                  data.ipv6.minTime > 0
                    ? getLatencyClassName(data.ipv6.minTime)
                    : 'text-text-muted',
                )}
              >
                {data.ipv6.minTime > 0 ? formatTime(data.ipv6.minTime) : '-'}
              </p>
            </div>
            <div className="text-center">
              <p className="caption">{tr('gateway.avg')}</p>
              <p
                className={cn(
                  'body-small font-medium',
                  data.ipv6.avgTime > 0
                    ? getLatencyClassName(data.ipv6.avgTime)
                    : 'text-text-muted',
                )}
              >
                {data.ipv6.avgTime > 0 ? formatTime(data.ipv6.avgTime) : '-'}
              </p>
            </div>
            <div className="text-center">
              <p className="caption">{tr('gateway.max')}</p>
              <p
                className={cn(
                  'body-small font-medium',
                  data.ipv6.maxTime > 0
                    ? getLatencyClassName(data.ipv6.maxTime)
                    : 'text-text-muted',
                )}
              >
                {data.ipv6.maxTime > 0 ? formatTime(data.ipv6.maxTime) : '-'}
              </p>
            </div>
          </div>
          <CardRow
            label={tr('gateway.packets')}
            value={`${data.ipv6.received}/${data.ipv6.sent}`}
            status={getPacketLossStatus(data.ipv6.lossPercent)}
          />
        </>
      ) : null}
    </Card>
  );
}
