import { toApiError } from '@mustardseednetworks/auth-ui/errors';
import { useQuery } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { api } from '../../../../api/client';
import { cn, radius, spacing } from '../../../../styles/theme';
import type { DeviceRetentionResponse } from '../../../../types/generated/device-retention-response';
import { ApiActionError } from '../../../ui/ApiActionError';

/** Says when Seed deletes a device it no longer hears, and which devices it never gets to. */
export function DeviceRetentionNote() {
  const { t } = useTranslation('settings');
  const { data, error, refetch } = useQuery({
    queryKey: ['device-retention'],
    queryFn: () => api.get<DeviceRetentionResponse>('/api/v1/security/devices/retention'),
  });
  if (error) {
    return (
      <ApiActionError
        error={toApiError(error)}
        onRetry={() => void refetch()}
        data-testid="device-retention-error"
      />
    );
  }
  if (!data) {
    return null;
  }
  const { scanDays, ...notChecked } = data;
  const reasons = (
    ['networkNotKnown', 'networkNotScanned', 'linkLocalNotKnown', 'notAsked'] as const
  ).filter((reason) => notChecked[reason] > 0);
  return (
    <div
      data-testid="device-retention"
      className={cn(
        spacing.pad.sm,
        radius.lg,
        'stack-xs body-small border border-surface-border bg-surface-base text-text-muted',
      )}
    >
      <p className="font-medium text-text-primary">{t('discovery.deviceRetention.title')}</p>
      {scanDays > 0 ? (
        <>
          <p>{t('discovery.deviceRetention.deleted', { count: scanDays })}</p>
          <p>{t('discovery.deviceRetention.kept')}</p>
          <ul className="stack-xs pl-indent list-disc" data-testid="device-retention-kept">
            {(['keptClass', 'keptFinding', 'keptAlert', 'keptTarget'] as const).map((reason) => (
              <li key={reason}>{t(`discovery.deviceRetention.${reason}`)}</li>
            ))}
          </ul>
        </>
      ) : (
        <p>{t('discovery.deviceRetention.never')}</p>
      )}
      {scanDays > 0 && reasons.length > 0 ? (
        <>
          <p>{t('discovery.deviceRetention.notChecked')}</p>
          <ul className="stack-xs pl-indent list-disc" data-testid="device-retention-not-checked">
            {reasons.map((reason) => (
              <li key={reason}>
                {t(`discovery.deviceRetention.${reason}`, { count: notChecked[reason] })}
              </li>
            ))}
          </ul>
        </>
      ) : null}
    </div>
  );
}
