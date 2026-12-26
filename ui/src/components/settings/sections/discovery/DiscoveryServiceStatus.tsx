import { Button } from '@mustardseednetworks/ui-shared/Button';
import { useTranslation } from 'react-i18next';
import { cn, layout, radius, spacing, status as statusColor } from '../../../../styles/theme';
import type { DiscoveryServiceStatusResponse } from '../../../../types/generated/discovery-service-status-response';

interface DiscoveryServiceStatusProps {
  status: DiscoveryServiceStatusResponse | null;
  loading: boolean;
  onRefresh: () => void;
}

/**
 * Displays the current discovery service status.
 * Shows running/scanning state, device count, active methods, and how much of
 * each subnet the last sweep probed.
 */
export function DiscoveryServiceStatus({
  status,
  loading,
  onRefresh,
}: DiscoveryServiceStatusProps) {
  const { t } = useTranslation('settings');

  if (!status) {
    return null;
  }

  // Helper to get status indicator color
  const getStatusIndicatorColor = (): string => {
    if (!status.running) {
      return statusColor.bg.error;
    }
    if (status.scanning) {
      return 'bg-status-warning animate-pulse';
    }
    return statusColor.bg.success;
  };

  // Helper to get status text
  const getStatusText = (): string => {
    if (!status.running) {
      return t('discovery.serviceStatus.stopped');
    }
    if (status.scanning) {
      return t('discovery.serviceStatus.scanning');
    }
    return t('discovery.serviceStatus.running');
  };

  const coverage = status.sweepCoverage;

  return (
    <div
      className={cn(
        spacing.pad.sm,
        radius.lg,
        'border',
        status.running
          ? 'bg-status-success/10 border-status-success/30'
          : 'bg-status-error/10 border-status-error/30',
      )}
    >
      <div className={layout.flex.between}>
        <div className={layout.inline.default}>
          <div className={cn('w-2 h-2', radius.full, getStatusIndicatorColor())} />
          <span className="body-small font-medium text-text-primary">{getStatusText()}</span>
        </div>
        <Button variant="ghost" size="sm" onClick={onRefresh} disabled={loading}>
          {loading ? '...' : t('discovery.serviceStatus.refresh')}
        </Button>
      </div>
      {status.running ? (
        <div
          className={cn(
            spacing.margin.top.inline,
            'grid grid-cols-2',
            spacing.gap.compact,
            'caption text-text-muted',
          )}
        >
          <div>
            <span className="font-medium">{t('discovery.serviceStatus.devices')}:</span>{' '}
            {status.deviceCount}
          </div>
          <div>
            <span className="font-medium">{t('discovery.serviceStatus.interface')}:</span>{' '}
            {status.interface || t('discovery.serviceStatus.autoInterface')}
          </div>
          <div>
            <span className="font-medium">{t('discovery.serviceStatus.subnet')}:</span>{' '}
            {status.subnet || '...'}
          </div>
          <div>
            <span className="font-medium">{t('discovery.serviceStatus.localIP')}:</span>{' '}
            {status.localIP || '...'}
          </div>
        </div>
      ) : null}
      {status.running && coverage.length > 0 ? (
        <div className={cn(spacing.margin.top.inline, 'caption text-text-muted')}>
          <span className="font-medium">{t('discovery.serviceStatus.sweepCoverage')}:</span>
          <ul data-testid="sweep-coverage">
            {coverage.map(({ subnet, swept, total, unfinished }) => (
              <li
                key={subnet}
                className={unfinished || swept < total ? 'text-status-warning' : undefined}
              >
                {t(
                  unfinished
                    ? 'discovery.serviceStatus.sweepUnfinishedSubnet'
                    : 'discovery.serviceStatus.sweepCoverageSubnet',
                  { subnet, swept, total },
                )}
              </li>
            ))}
          </ul>
          {coverage.some(({ unfinished }) => unfinished) ? (
            <p>
              {t('discovery.serviceStatus.sweepUnfinished')}
              {status.scanLimitMs > 0
                ? ` ${t('discovery.serviceStatus.sweepLimitTooShort', {
                    seconds: status.scanLimitMs / 1000,
                  })}`
                : null}
            </p>
          ) : null}
          {coverage.some(({ swept, total, unfinished }) => swept < total && !unfinished) ? (
            <p>{t('discovery.serviceStatus.sweepPartial')}</p>
          ) : null}
        </div>
      ) : null}
      {status.running && status.neighbourTableUnreadable ? (
        <p className={cn(spacing.margin.top.inline, 'caption text-status-warning')}>
          {t('discovery.serviceStatus.neighbourTableUnreadable')}
        </p>
      ) : null}
      {status.activeMethods && status.activeMethods.length > 0 ? (
        <div className={cn(spacing.margin.top.inline, 'flex flex-wrap', spacing.gap.tight)}>
          {status.activeMethods.map((method) => (
            <span
              key={method}
              className={cn(
                spacing.chip.sm,
                'bg-surface-base',
                radius.default,
                'caption text-text-muted',
              )}
            >
              {method}
            </span>
          ))}
        </div>
      ) : null}
    </div>
  );
}
