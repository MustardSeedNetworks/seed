/**
 * SLADashboardCard Component
 *
 * Purpose: Surfaces the active anomalies detected by the active-monitoring probe
 * engine (source=probe, ADR-0025), read from the unified anomaly store
 * (ADR-0021). The legacy SLA/scoring/alerts sections were removed with the dead
 * health_check_results read-path (ADR-0026); SLA/scoring on probe_results, if
 * rebuilt, is a future feature and the component will be renamed then.
 *
 * Key Features:
 * - Active anomaly count with severity-tinted emphasis
 * - Periodic refresh
 *
 * Usage:
 * ```typescript
 * <SLADashboardCard />
 * ```
 *
 * Dependencies: BaseCard, Card UI components, Icons, theme utilities
 * State: Fetches the active anomaly count, updates periodically
 */

import { toApiError } from '@mustardseednetworks/auth-ui/errors';
import type { ActionErrorValue } from '@mustardseednetworks/ui-shared/ActionError';
import { Card } from '@mustardseednetworks/ui-shared/Card';
import { Shield } from 'lucide-react';
import type React from 'react';
import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api } from '../../api';
import { type CardStatus, useCardStatusLabel } from '../../hooks/useCardStatusLabel';
import { cn, icon as iconTokens, radius, spacing, status as statusColor } from '../../styles/theme';
import type { ProbeAnomaliesResponse } from '../../types/generated/probe-anomalies-response';
import { ApiActionError } from '../ui/ApiActionError';

interface SLADashboardCardProps {
  className?: string;
}

async function fetchActiveAnomalyCount(): Promise<number> {
  const data = await api.get<ProbeAnomaliesResponse>('/api/v1/telemetry/probes/anomalies');
  return data.activeCount;
}

export function SLADashboardCard({ className }: SLADashboardCardProps): React.ReactElement {
  const { t } = useTranslation('cards');
  const statusLabel = useCardStatusLabel();
  const [anomalyCount, setAnomalyCount] = useState(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<ActionErrorValue | null>(null);

  // A promise chain, not try/finally: the React Compiler cannot lower a
  // finally clause and would skip the whole component.
  const fetchData = (): Promise<void> => {
    setLoading(true);
    setError(null);
    return fetchActiveAnomalyCount()
      .then((count) => {
        setAnomalyCount(count);
      })
      .catch((err: unknown) => {
        setError(toApiError(err));
      })
      .finally(() => setLoading(false));
  };

  useEffect(() => {
    void fetchData();
    // Refresh every 60 seconds
    const interval = setInterval(() => {
      void fetchData();
    }, 60000);
    return (): void => clearInterval(interval);
  }, [fetchData]);

  const overallStatus = (): CardStatus => {
    if (loading) {
      return 'loading';
    }
    if (error) {
      return 'error';
    }
    return anomalyCount > 0 ? 'warning' : 'success';
  };

  const status = overallStatus();

  return (
    <Card
      data-testid="card"
      title={t('slaDashboard.title')}
      subtitle={t('slaDashboard.subtitle')}
      icon={<Shield className={iconTokens.size.md} />}
      status={status}
      statusLabel={statusLabel(status)}
      className={className}
    >
      {loading ? (
        <div className={cn('animate-pulse stack-lg', spacing.pad.default)}>
          <div className="h-16 bg-surface-hover rounded-lg" />
        </div>
      ) : null}
      <ApiActionError
        error={error}
        onRetry={(): void => void fetchData()}
        className={spacing.pad.default}
        data-testid="sla-action-error"
      />
      {loading || error ? null : (
        <div className={cn('stack-lg', spacing.pad.default)}>
          <div>
            <h4 className="caption mb-2">{t('slaDashboard.anomalies')}</h4>
            <div className="flex items-center gap-compact">
              <span
                className={cn(
                  'heading-1',
                  anomalyCount > 0 ? statusColor.text.warning : 'text-text-primary',
                )}
              >
                {anomalyCount}
              </span>
              {anomalyCount > 0 ? (
                <span
                  className={cn(
                    'text-xs px-cell py-0.5 bg-status-warning/10 text-status-warning-strong',
                    radius.full,
                  )}
                >
                  {t('slaDashboard.detected')}
                </span>
              ) : null}
            </div>
          </div>
        </div>
      )}
    </Card>
  );
}
