import { Tooltip } from '@mustardseednetworks/ui-shared/Tooltip';
import { useTranslation } from 'react-i18next';
import { cn, radius, spacing, status as statusColor, timing } from '../../styles/theme';
import type { TestResult } from '../../types/generated/health-check-run-response';

/** Stacked phase bar and legend for one HTTP result. */
export function HealthCheckTimingBar({ result }: { result: TestResult }): React.JSX.Element | null {
  const { t } = useTranslation('cards');
  // Prefer total latency; fall back to sum of phases so we can still render on failures
  const safeNum = (v: number | undefined): number =>
    v !== undefined && Number.isFinite(v) ? v : 0;
  const dns = safeNum(result.dnsLatency);
  const tcp = safeNum(result.tcpConnect);
  const tls = safeNum(result.tlsLatency);
  const ttfb = safeNum(result.ttfbLatency);
  const total =
    result.latency && Number.isFinite(result.latency) && result.latency > 0
      ? result.latency
      : dns + tcp + tls + ttfb;

  // Guard against NaN, Infinity, and zero/negative values
  if (!(total && Number.isFinite(total)) || total <= 0) {
    return null;
  }

  // Download time is what's left after subtracting known phases
  const download = Math.max(0, total - dns - tcp - tls - ttfb);

  // Get status-based text color for legend (bar colors stay fixed for phase identification)
  const getStatusTextColor = (status?: TestResult['testStatus']): string => {
    if (status === 'error') {
      return statusColor.text.error;
    }
    if (status === 'warning') {
      return statusColor.text.warning;
    }
    return 'text-text-muted';
  };

  // Segment colors are fixed per-phase for consistent identification
  // Using dark mode aware colors from theme
  // Status is indicated only via text color in the legend
  const segments = (
    [
      {
        helpKey: 'health.timingHelp.dns',
        label: t('health.timingDns'),
        value: dns,
        color: timing.dns.bg,
        status: result.dnsStatus,
      },
      {
        helpKey: 'health.timingHelp.tcp',
        label: t('health.timingTcp'),
        value: tcp,
        color: timing.tcp.bg,
        status: result.tcpStatus,
      },
      {
        helpKey: 'health.timingHelp.tls',
        label: t('health.timingTls'),
        value: tls,
        color: timing.tls.bg,
        status: result.tlsStatus,
      },
      {
        helpKey: 'health.timingHelp.wait',
        label: t('health.timingWait'),
        value: ttfb,
        color: timing.wait.bg,
        status: result.ttfbStatus,
      },
      {
        helpKey: 'health.timingHelp.download',
        label: t('health.timingDownload'),
        value: download,
        color: timing.download.bg,
        status: undefined,
      },
    ] as const
  ).filter((s) => s.value > 0 && Number.isFinite(s.value));

  if (segments.length === 0) {
    return null;
  }

  const fmt = (ms: number): string =>
    ms >= 1000 ? `${(ms / 1000).toFixed(1)}s` : `${Math.round(ms)}ms`;

  return (
    <div className={spacing.micro.mtCompactMd}>
      {/* Stacked bar */}
      <div className={cn('h-2', radius.full, 'overflow-hidden flex bg-surface-sunken')}>
        {segments.map((seg, i) => {
          const widthPercent = Math.min(100, Math.max(0, (seg.value / total) * 100));
          return (
            <div
              aria-hidden="true"
              key={seg.label}
              className={cn(
                'h-full',
                seg.color,
                i === 0 ? 'rounded-l-full' : '',
                i === segments.length - 1 ? 'rounded-r-full' : '',
              )}
              style={{ width: `${widthPercent}%` }}
            />
          );
        })}
      </div>
      {/* Legend with tooltips */}
      <div
        className={cn(
          'flex flex-wrap gap-x-3',
          spacing.margin.top.tight,
          'caption',
          spacing.micro.gap,
        )}
      >
        {segments.map((seg) => (
          <Tooltip key={seg.label} text={t(seg.helpKey)} side="bottom">
            {/* raw-control: timing-bar legend segment with a colour dot, a Tooltip target and no action */}
            <button
              type="button"
              data-testid="http-timing-segment"
              className={cn(
                'inline-flex min-h-6 items-center',
                spacing.gap.tight,
                getStatusTextColor(seg.status),
              )}
            >
              <span className={cn('inline-block w-2 h-2', radius.full, seg.color)} />
              {seg.label} {fmt(seg.value)}
            </button>
          </Tooltip>
        ))}
      </div>
    </div>
  );
}
