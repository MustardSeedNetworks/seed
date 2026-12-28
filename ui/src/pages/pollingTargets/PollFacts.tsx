import { useLocale } from '@mustardseednetworks/ui-shared/useLocale';
import type { JSX } from 'react';
import { useTranslation } from 'react-i18next';
import type { PollingTargetResponse } from '../../types/generated/polling-target-response';
import { DetailFacts } from '../../ui/ListDetail';

export function PollFacts({
  target,
  unlicensed,
}: {
  target: PollingTargetResponse;
  unlicensed: boolean;
}): JSX.Element {
  const { t } = useTranslation(['pages', 'common']);
  const locale = useLocale();
  return (
    <DetailFacts
      items={[
        ...(unlicensed
          ? []
          : [
              {
                label: t('pollingTargets.labelInterval'),
                value: `${target.pollIntervalSeconds}s`,
              },
            ]),
        {
          label: t('pollingTargets.labelEnabled'),
          value: target.enabled ? t('common:status.yes') : t('common:status.no'),
        },
        {
          label: t('pollingTargets.labelLastPoll'),
          value: target.lastPolledAt
            ? new Date(target.lastPolledAt).toLocaleString(locale)
            : t('common:status.never'),
        },
        {
          label: t('pollingTargets.labelLastSuccess'),
          testId: 'target-last-success',
          value: target.lastSuccessAt
            ? new Date(target.lastSuccessAt).toLocaleString(locale)
            : t('common:status.never'),
        },
        {
          label: t('pollingTargets.labelLastStatus'),
          testId: 'target-last-status',
          value: target.lastError || target.lastStatus || '—',
          prose: Boolean(target.lastError),
        },
      ]}
    />
  );
}
