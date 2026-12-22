/**
 * ReportsCard lists generated reports and offers generate / download / delete.
 *
 * Presentational only: the data and the actions come in as props, which is what
 * lets the stories assert on real rendered output rather than a mock server.
 * The fetching lives in useReports.
 */

import type { ActionErrorValue } from '@mustardseednetworks/ui-shared/ActionError';
import { Button } from '@mustardseednetworks/ui-shared/Button';
import { Card, CardDivider, CardRow } from '@mustardseednetworks/ui-shared/Card';
import { useTranslation } from 'react-i18next';
import { type CardStatus, useCardStatusLabel } from '../../hooks/useCardStatusLabel';
import { isUnfinished } from '../../lib/reportStatus';
import { cn, spacing } from '../../styles/theme';
import type { ReportInfo } from '../../types/generated/reports-response';
import { ApiActionError } from '../ui/ApiActionError';

export interface ReportsCardProps {
  reports: ReportInfo[];
  loading?: boolean;
  /** Why the list could not be loaded. */
  error?: ActionErrorValue | null;
  /** Why the last generate or delete failed. */
  actionError?: ActionErrorValue | null;
  onRetryLoad?: () => void;
  /** Undefined for a viewer: generate and delete are operator-gated. */
  onGenerate?: () => void;
  onDelete?: (id: string) => void;
  generating?: boolean;
}

type CardsT = ReturnType<typeof useTranslation<'cards'>>['t'];

function reportStatus(t: CardsT, status: string): string {
  switch (status) {
    case 'pending':
      return t('reports.statuses.pending');
    case 'generating':
      return t('reports.statuses.generating');
    case 'complete':
      return t('reports.statuses.complete');
    case 'failed':
      return t('reports.statuses.failed');
    default:
      return status;
  }
}

function cardStatus(
  reports: ReportInfo[],
  loading: boolean,
  error: ActionErrorValue | null,
): CardStatus {
  if (loading) {
    return 'loading';
  }
  if (error) {
    return 'error';
  }
  if (reports.some((r) => r.status === 'failed')) {
    return 'warning';
  }
  return reports.length > 0 ? 'success' : 'unknown';
}

export function ReportsCard({
  reports,
  loading = false,
  error = null,
  actionError = null,
  onRetryLoad,
  onGenerate,
  onDelete,
  generating = false,
}: ReportsCardProps): React.ReactElement {
  const { t } = useTranslation('cards');
  const statusLabel = useCardStatusLabel();
  const status = cardStatus(reports, loading, error ?? actionError);

  return (
    <Card
      title={t('reports.title')}
      status={status}
      statusLabel={statusLabel(status)}
      headerAction={
        onGenerate ? (
          <Button
            variant="primary"
            size="sm"
            onClick={onGenerate}
            loading={generating}
            data-testid="reports-generate"
          >
            {t('reports.generate')}
          </Button>
        ) : undefined
      }
    >
      <ApiActionError error={error} onRetry={onRetryLoad} data-testid="reports-load-error" />
      <ApiActionError error={actionError} onRetry={onGenerate} data-testid="report-action-error" />

      {!error && reports.length === 0 && !loading ? (
        <p className={cn('caption', spacing.margin.top.inline)}>{t('reports.empty')}</p>
      ) : null}

      {reports.map((report, index) => (
        <div key={report.id} data-testid="report-row">
          {index > 0 ? <CardDivider /> : null}
          <CardRow label={report.name} value={report.format.toUpperCase()} />
          <CardRow label={t('reports.status')} value={reportStatus(t, report.status)} />
          {report.error ? (
            <ApiActionError
              error={{ message: report.error }}
              data-testid={`report-failed-${report.id}`}
            />
          ) : null}
          <div className={cn('flex gap-compact', spacing.margin.top.inline)}>
            {/* A report that has not finished has no file to fetch yet. */}
            {report.status === 'complete' ? (
              <a
                className="caption underline"
                href={`/api/v1/reports/${report.id}/download`}
                data-testid={`report-download-${report.id}`}
              >
                {t('reports.download')}
              </a>
            ) : null}
            {onDelete && terminalStatuses.has(report.status) ? (
              <Button
                variant="destructive"
                size="sm"
            {onDelete && !isUnfinished(report) ? (
              <button
                type="button"
                className="caption underline text-status-error"
                onClick={() => onDelete(report.id)}
                data-testid={`report-delete-${report.id}`}
              >
                {t('reports.delete')}
              </Button>
            ) : null}
          </div>
        </div>
      ))}
    </Card>
  );
}
