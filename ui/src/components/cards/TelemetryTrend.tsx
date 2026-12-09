/**
 * TelemetryTrend: the last day under a live card's value (#325).
 *
 * The cards show this instant; an intermittent fault is the one they miss. The
 * telemetry engine records the same measurements every minute, and this draws
 * the hourly series with its summary in text, so the numbers read on a phone
 * where nothing hovers. Link state is a strip of hours rather than a line: it
 * is up or down, and one down sample in an hour is the flap worth seeing.
 */

import { toApiError } from '@mustardseednetworks/auth-ui/errors';
import type { JSX } from 'react';
import { useTranslation } from 'react-i18next';
import { useTelemetryHistory } from '../../hooks/useTelemetryHistory';
import { formatTime } from '../../lib/format';
import { cn, spacing } from '../../styles/theme';
import type { TelemetryHourPoint } from '../../types/generated/telemetry-history-response';
import { ApiActionError } from '../ui/ApiActionError';
import { Sparkline } from '../ui/Sparkline';

export type TelemetryTrendKind = 'gateway' | 'dns' | 'link';

interface TelemetryTrendViewProps {
  kind: TelemetryTrendKind;
  points: TelemetryHourPoint[];
  /** Latency at which the line turns to warning; the card's own threshold. */
  threshold?: number;
}

function latencies(kind: 'gateway' | 'dns', points: TelemetryHourPoint[]): number[] {
  const values: number[] = [];
  for (const p of points) {
    const v = kind === 'gateway' ? p.gatewayLatencyMs : p.dnsQueryMs;
    if (v !== undefined) {
      values.push(v);
    }
  }
  return values;
}

function LatencyTrend({
  kind,
  points,
  threshold,
}: TelemetryTrendViewProps & { kind: 'gateway' | 'dns' }): JSX.Element {
  const { t } = useTranslation('cards');
  const values = latencies(kind, points);
  const testId = `${kind}-trend`;
  if (values.length < 2) {
    return (
      <p className="caption text-text-muted" data-testid={`${testId}-collecting`}>
        {t('trend.collecting')}
      </p>
    );
  }
  const avg = values.reduce((a, b) => a + b, 0) / values.length;
  const peak = Math.max(...values);
  const worstLoss =
    kind === 'gateway' ? Math.max(0, ...points.map((p) => p.gatewayLossPct ?? 0)) : 0;
  const summary = t('trend.latencySummary', { avg: formatTime(avg), peak: formatTime(peak) });
  return (
    <div className={cn('flex items-center flex-wrap', spacing.gap.compact)} data-testid={testId}>
      <span className="caption text-text-muted">{t('trend.last24h')}</span>
      <Sparkline
        data={values}
        type="latency"
        size="lg"
        {...(threshold === undefined ? {} : { threshold })}
        label={t('trend.latencyLabel', { summary })}
      />
      <span className="caption tabular-nums text-text-primary" data-testid={`${testId}-summary`}>
        {summary}
      </span>
      {worstLoss > 0 ? (
        <span
          className="caption tabular-nums text-status-warning-strong"
          data-testid={`${testId}-loss`}
        >
          {t('trend.worstLoss', { loss: Math.round(worstLoss) })}
        </span>
      ) : null}
    </div>
  );
}

function LinkTrend({ points }: { points: TelemetryHourPoint[] }): JSX.Element {
  const { t } = useTranslation('cards');
  const hours = points.filter((p) => p.linkSamples > 0);
  if (hours.length === 0) {
    return (
      <p className="caption text-text-muted" data-testid="link-trend-collecting">
        {t('trend.collecting')}
      </p>
    );
  }
  const downHours = hours.filter((p) => p.linkDownSamples > 0).length;
  const summary =
    downHours === 0
      ? t('trend.linkStable', { count: hours.length })
      : t('trend.linkDown', { count: downHours, total: hours.length });
  return (
    <div
      className={cn('flex items-center flex-wrap', spacing.gap.compact)}
      data-testid="link-trend"
    >
      <span className="caption text-text-muted">{t('trend.last24h')}</span>
      <div role="img" aria-label={summary} className="flex gap-px">
        {hours.map((p) => (
          <span
            key={p.bucket}
            data-testid={p.linkDownSamples > 0 ? 'link-trend-down-hour' : 'link-trend-up-hour'}
            className={cn(
              'inline-block w-1.5 h-4 rounded-sm',
              p.linkDownSamples > 0 ? 'bg-status-error' : 'bg-status-success',
            )}
          />
        ))}
      </div>
      <span
        className={cn('caption', downHours > 0 ? 'text-status-error-strong' : 'text-text-primary')}
        data-testid="link-trend-summary"
      >
        {summary}
      </span>
    </div>
  );
}

/** The trend for one card, from data already fetched. */
export function TelemetryTrendView({
  kind,
  points,
  threshold,
}: TelemetryTrendViewProps): JSX.Element {
  if (kind === 'link') {
    return <LinkTrend points={points} />;
  }
  return (
    <LatencyTrend kind={kind} points={points} {...(threshold === undefined ? {} : { threshold })} />
  );
}

/** The trend for one card, fetched from the shared telemetry history. */
export function TelemetryTrend({
  kind,
  threshold,
}: Omit<TelemetryTrendViewProps, 'points'>): JSX.Element | null {
  const { data, error, refetch } = useTelemetryHistory();
  if (error) {
    return (
      <ApiActionError
        error={toApiError(error)}
        onRetry={(): void => {
          void refetch();
        }}
        data-testid={`${kind}-trend-error`}
      />
    );
  }
  if (!data) {
    return null;
  }
  return (
    <TelemetryTrendView
      kind={kind}
      points={data.points}
      {...(threshold === undefined ? {} : { threshold })}
    />
  );
}
