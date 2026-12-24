import { Button } from '@mustardseednetworks/ui-shared/Button';
import { Tooltip } from '@mustardseednetworks/ui-shared/Tooltip';

/**
 * LogViewerCard - Dashboard card for system logs.
 *
 * Shows a summary view with:
 * - Total logs, error count, warning count
 * - Maximize icon in header to open full-screen modal
 * - Always live streaming by default
 *
 * Full log viewing, filtering, and searching is done in the LogViewerModal.
 *
 * Usage:
 * ```tsx
 * <LogViewerCard className="my-custom-class" />
 * ```
 */

import { Card, CardDivider, CardRow, CardValue } from '@mustardseednetworks/ui-shared/Card';
import type { JSX } from 'react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useRole } from '../../contexts/RoleContext';
import { type CardStatus, useCardStatusLabel } from '../../hooks/useCardStatusLabel';
import { useLogs } from '../../hooks/useLogs';
import { cn, icon as iconTokens, radius, spacing, status as statusColor } from '../../styles/theme';
import { ApiActionError } from '../ui/ApiActionError';
import { AlertCircle, AlertTriangle, FileText, Maximize2 } from '../ui/Icons';
import { LogViewerModal } from './LogViewerModal';

/** Props for the LogViewerCard component. */
export interface LogViewerCardProps {
  /** Additional CSS classes. */
  className?: string;
}

/**
 * LogViewerCard - Dashboard card for system logs.
 * Only an administrator may read the log, so for any other role the card says
 * so and asks the server for nothing.
 */
export function LogViewerCard({ className = '' }: LogViewerCardProps): JSX.Element {
  const { t } = useTranslation('common');
  const { isAdmin, loading, error } = useRole();

  if (isAdmin) {
    return <LogSummaryCard className={className} />;
  }
  return (
    <Card
      data-testid="card"
      title={t('logs.title')}
      icon={<FileText className={iconTokens.size.md} />}
      className={className}
    >
      <p data-testid="logs-admin-only" className="text-sm text-text-secondary">
        {loading ? t('logs.loading') : (error ?? t('logs.adminOnly'))}
      </p>
    </Card>
  );
}

/**
 * Shows summary stats (total, errors, warnings) and streaming status.
 * Full log viewing is done in the modal (click expand icon).
 */
function LogSummaryCard({ className }: LogViewerCardProps): JSX.Element {
  const { t } = useTranslation('common');
  // Always start streaming (live) by default
  const { stats, isStreaming, isLoading, error } = useLogs({
    maxLogs: 1000,
  });

  const [isModalOpen, setIsModalOpen] = useState(false);
  const statusLabel = useCardStatusLabel();

  // Calculate error and warning counts
  const errorCount = stats?.byLevel && 'ERROR' in stats.byLevel ? stats.byLevel.ERROR : 0;
  const warnCount = stats?.byLevel && 'WARN' in stats.byLevel ? stats.byLevel.WARN : 0;

  // Determine card status based on errors
  const getCardStatus = (): CardStatus => {
    if (isLoading) {
      return 'loading';
    }
    if (error) {
      return 'error';
    }
    if (errorCount > 0) {
      return 'warning';
    }
    return 'success';
  };

  const cardStatus = getCardStatus();

  if (isLoading) {
    return (
      <Card
        data-testid="card"
        title={t('logs.title')}
        icon={<FileText className={iconTokens.size.md} />}
        status="loading"
        statusLabel={statusLabel('loading')}
        className={className}
      >
        <CardValue value={t('logs.loading')} size="md" />
      </Card>
    );
  }

  if (error) {
    return (
      <Card
        data-testid="card"
        title={t('logs.title')}
        icon={<FileText className={iconTokens.size.md} />}
        status="error"
        statusLabel={statusLabel('error')}
        className={className}
      >
        <ApiActionError error={error} data-testid="logs-action-error" />
      </Card>
    );
  }

  return (
    <Card
      title={t('logs.title')}
      icon={<FileText className={iconTokens.size.md} />}
      status={cardStatus}
      statusLabel={statusLabel(cardStatus)}
      className={className}
      headerAction={
        <div className="flex items-center gap-compact">
          {/* Streaming indicator */}
          <span
            className={cn(
              spacing.chip.sm,
              radius.md,
              'text-xs font-medium',
              isStreaming
                ? 'bg-status-success/15 text-status-success-strong'
                : 'bg-surface-hover text-text-muted',
            )}
          >
            {isStreaming ? t('logs.streaming') : t('logs.paused')}
          </span>

          {/* Full Screen button */}
          <Tooltip text={t('logs.fullScreen')}>
            <Button
              variant="ghost"
              size="sm"
              iconOnly
              icon={<Maximize2 className={iconTokens.size.sm} aria-hidden="true" />}
              onClick={() => setIsModalOpen(true)}
              data-testid="logs-card-maximize"
              aria-label={t('logs.openFullScreen')}
            />
          </Tooltip>
        </div>
      }
    >
      {/* Main stat - total logs */}
      <CardValue value={stats?.totalCount ?? 0} size="lg" />
      <CardRow label={t('logs.totalLogs')} value="" />
      <CardDivider />
      {/* Error count */}
      <div className="flex-between">
        <div className="flex items-center gap-compact">
          <AlertCircle className={cn(iconTokens.size.sm, statusColor.text.error)} />
          <span className="text-sm text-text-secondary">{t('logs.errors')}</span>
        </div>
        <span
          className={cn(
            'text-sm font-medium',
            errorCount > 0 ? statusColor.text.error : 'text-text-muted',
          )}
        >
          {errorCount}
        </span>
      </div>
      {/* Warning count */}
      <div className="flex-between">
        <div className="flex items-center gap-compact">
          <AlertTriangle className={cn(iconTokens.size.sm, statusColor.text.warning)} />
          <span className="text-sm text-text-secondary">{t('logs.warnings')}</span>
        </div>
        <span
          className={cn(
            'text-sm font-medium',
            warnCount > 0 ? statusColor.text.warning : 'text-text-muted',
          )}
        >
          {warnCount}
        </span>
      </div>
      {/* Errors in last hour */}
      {stats?.errorsLastHour !== undefined && stats.errorsLastHour > 0 && (
        <>
          <CardDivider />
          <CardRow
            label={t('logs.errorsLastHour')}
            value={stats.errorsLastHour}
            status={stats.errorsLastHour > 0 ? 'error' : 'success'}
          />
        </>
      )}
      {/* Full Screen Modal */}
      <LogViewerModal isOpen={isModalOpen} onClose={() => setIsModalOpen(false)} />
    </Card>
  );
}

export default LogViewerCard;
