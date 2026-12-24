/**
 * The edition this Seed runs on, and what is wrong with its license when it
 * grants nothing (#4408), and the way to change it.
 */

import { CollapsibleSection } from '@mustardseednetworks/ui-shared/CollapsibleSection';
import type { JSX } from 'react';
import { useTranslation } from 'react-i18next';
import { type LicenseStatus, useLicense } from '../../../contexts/LicenseContext';
import {
  hasLicenseProblem,
  KeptHistory,
  LicenseEnding,
  LicenseProblem,
  licenseDate,
} from '../../app/LicenseNotice';
import { LicenseChange } from './LicenseChange';

export function LicenseSettings(): JSX.Element | null {
  const { t } = useTranslation('settings');
  const { status } = useLicense();
  if (status === null) {
    return null;
  }
  const problem = hasLicenseProblem(status);
  return (
    <CollapsibleSection
      data-testid="license-settings-section"
      title={t('sections.license')}
      defaultOpen={problem || Boolean(status.daysLeft) || Boolean(status.restartFor)}
    >
      <div className="stack body-small">
        <LicenseTerms status={status} />
        {problem ? <LicenseProblem status={status} /> : null}
        <LicenseEnding status={status} />
        <KeptHistory status={status} />
        {status.activated || problem ? null : (
          <p className="text-text-muted">{t('license.none')}</p>
        )}
        <LicenseChange status={status} />
      </div>
    </CollapsibleSection>
  );
}

function LicenseTerms({ status }: { status: LicenseStatus }): JSX.Element {
  const { t, i18n } = useTranslation('settings');
  const expires = (): string => {
    if (status.isTrialMode) {
      return status.trialDaysLeft
        ? t('license.trialDaysLeft', { count: status.trialDaysLeft })
        : t('license.trialLastDay');
    }
    return status.expiresAt ? licenseDate(status.expiresAt, i18n.language) : t('license.never');
  };
  return (
    <dl className="stack-sm">
      <div className="flex justify-between">
        <dt className="text-text-muted">{t('license.edition')}</dt>
        <dd data-testid="license-edition">{status.tier}</dd>
      </div>
      {status.activated ? (
        <div className="flex justify-between">
          <dt className="text-text-muted">{t('license.expires')}</dt>
          <dd data-testid="license-expires">{expires()}</dd>
        </div>
      ) : null}
    </dl>
  );
}
