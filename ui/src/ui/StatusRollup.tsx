/**
 * The shared StatusRollup with its state words in the operator's language,
 * from `common:status.rollup*`.
 */
import {
  StatusRollup as SharedStatusRollup,
  type StatusRollupProps,
} from '@mustardseednetworks/ui-shared/StatusRollup';
import { useTranslation } from 'react-i18next';

export function StatusRollup(props: Omit<StatusRollupProps, 'stateLabels'>) {
  const { t } = useTranslation('common');
  return (
    <SharedStatusRollup
      {...props}
      stateLabels={{
        ok: t('status.rollupOk'),
        warn: t('status.rollupWarn'),
        crit: t('status.rollupCrit'),
        unknown: t('status.rollupNoData'),
        idle: t('status.rollupIdle'),
      }}
    />
  );
}
