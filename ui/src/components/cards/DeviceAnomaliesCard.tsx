/**
 * DeviceAnomaliesCard: the problems the SNMP rules found on polled devices,
 * and the duplicate IP addresses and rogue DHCP servers Seed found on the
 * wire, most urgent first. Each row leads with what was measured against what
 * threshold (the finding), then what to do. The card does not render without
 * the anomaly_detection feature, and with nothing found it says so in one line.
 */

import { toApiError } from '@mustardseednetworks/auth-ui/errors';
import { Card, type CardStatus } from '@mustardseednetworks/ui-shared/Card';
import type { JSX } from 'react';
import { useTranslation } from 'react-i18next';
import { useCardStatusLabel } from '../../hooks/useCardStatusLabel';
import { useSnmpAnomalies } from '../../hooks/useSnmpAnomalies';
import { useWiredAnomalies } from '../../hooks/useWiredAnomalies';
import type { Anomaly } from '../../types/generated/snmp-anomalies-response';
import { ApiActionError } from '../ui/ApiActionError';
import { RequireFeature } from '../ui/RequireFeature';
import { severityStyle } from '../wifi/severity';

function cardStatus(anomalies: Anomaly[]): CardStatus {
  if (anomalies.some((a) => a.severity === 'critical' || a.severity === 'error')) {
    return 'error';
  }
  return anomalies.length > 0 ? 'warning' : 'success';
}

export function DeviceAnomalyList({ anomalies }: { anomalies: Anomaly[] }): JSX.Element {
  const { t } = useTranslation('cards');
  if (anomalies.length === 0) {
    return (
      <p data-testid="device-anomalies-empty" className="text-sm text-text-muted">
        {t('deviceAnomalies.empty')}
      </p>
    );
  }
  const sorted = [...anomalies].sort(
    (a, b) => severityStyle(b.severity).rank - severityStyle(a.severity).rank,
  );
  return (
    <ul data-testid="device-anomaly-list" className="stack-sm">
      {sorted.map((a) => (
        <li
          key={`${a.defKey}:${a.subject.id}`}
          data-testid="device-anomaly-row"
          data-def={a.defKey}
          className="rounded-md border border-surface-border bg-surface-base pad-sm stack-2xs"
        >
          <div className="flex items-center gap-compact flex-wrap">
            <span
              className={`rounded-full px-cell py-0.5 text-xs font-medium uppercase ${severityStyle(a.severity).badge}`}
            >
              {a.severity}
            </span>
            <span className="text-sm font-medium text-text-primary">{a.title}</span>
            <span className="text-xs text-text-secondary break-all">{a.evidence?.device}</span>
          </div>
          {a.evidence?.finding ? (
            <p data-testid="device-anomaly-finding" className="text-sm text-text-primary">
              {a.evidence.finding}
            </p>
          ) : null}
          {a.impact ? <p className="text-xs text-text-secondary">{a.impact}</p> : null}
          <p data-testid="device-anomaly-recommendation" className="text-xs text-text-secondary">
            {a.recommendation}
          </p>
        </li>
      ))}
    </ul>
  );
}

function DeviceAnomaliesBody(): JSX.Element {
  const { t } = useTranslation('cards');
  const statusLabel = useCardStatusLabel();
  const snmp = useSnmpAnomalies();
  const wired = useWiredAnomalies();
  const anomalies =
    snmp.data && wired.data ? [...snmp.data.anomalies, ...wired.data.anomalies] : undefined;
  const error = snmp.error ?? wired.error;
  const status: CardStatus = anomalies ? cardStatus(anomalies) : 'unknown';
  return (
    <Card
      data-testid="device-anomalies-card"
      title={t('deviceAnomalies.title')}
      subtitle={t('deviceAnomalies.subtitle')}
      status={status}
      statusLabel={statusLabel(status)}
    >
      <ApiActionError
        error={error ? toApiError(error) : null}
        onRetry={(): void => {
          void snmp.refetch();
          void wired.refetch();
        }}
        data-testid="device-anomalies-error"
      />
      {anomalies ? <DeviceAnomalyList anomalies={anomalies} /> : null}
    </Card>
  );
}

export function DeviceAnomaliesCard(): JSX.Element {
  return (
    <RequireFeature feature="anomaly_detection">
      <DeviceAnomaliesBody />
    </RequireFeature>
  );
}
