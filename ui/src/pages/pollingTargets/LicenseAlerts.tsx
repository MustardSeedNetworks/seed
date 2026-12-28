import { Alert } from '@mustardseednetworks/ui-shared/Alert';
import type { JSX } from 'react';
import { useTranslation } from 'react-i18next';
import type { UsePollingTargetsResult } from '../../hooks/usePollingTargets';

/** What the license keeps from being polled. */
export function LicenseAlerts({
  license,
  upgradeHint,
}: {
  license: UsePollingTargetsResult['license'];
  upgradeHint: string;
}): JSX.Element {
  const { t } = useTranslation('pages');
  return (
    <>
      {license.needed ? (
        <div data-testid="polling-needs-license">
          <Alert tone="info">
            {t('pollingTargets.needsLicense')} {upgradeHint}
          </Alert>
        </div>
      ) : null}
      {license.pastLimit > 0 ? (
        <div data-testid="targets-past-limit">
          <Alert tone="warning">
            {t('pollingTargets.pastLimit', { count: license.pastLimit, limit: license.limit })}
          </Alert>
        </div>
      ) : null}
    </>
  );
}
