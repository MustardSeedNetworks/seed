/**
 * A license that grants nothing, or a run on a lower edition than the last
 * one, on every page (#4408): without it Seed runs as Free and only the
 * missing features show. A trial that ended is news once, on the first run
 * after it; Settings > License keeps saying so.
 */

import type { JSX } from 'react';
import { useTranslation } from 'react-i18next';
import { type LicenseStatus, useLicense } from '../../contexts/LicenseContext';
import { cn, radius, spacing } from '../../styles/theme';
import { HostStepCommand } from '../ui/HostStepCommand';

const REASONS = [
  'misplaced',
  'unreadable',
  'malformed',
  'unverified',
  'otherDevice',
  'expired',
  'trialExpired',
  'missing',
] as const;

export function hasLicenseProblem(status: LicenseStatus): boolean {
  return Boolean(status.reason ?? status.previousTier);
}

/** Which history outlives a lost license, and until when (#4497). */
export function KeptHistory({ status }: { status: LicenseStatus }): JSX.Element | null {
  const { t, i18n } = useTranslation('common');
  if (!status.historyTier) {
    return null;
  }
  return (
    <p data-testid="license-history">
      {status.historyUntil
        ? t('licenseNotice.historyUntil', {
            edition: status.historyTier,
            tier: status.tier,
            date: new Date(status.historyUntil).toLocaleDateString(i18n.language),
          })
        : t('licenseNotice.historyHeld', { edition: status.historyTier })}
    </p>
  );
}

/** What is wrong with the license, the file, and the command that fixes it. */
export function LicenseProblem({ status }: { status: LicenseStatus }): JSX.Element {
  const { t } = useTranslation('common');
  const reason = REASONS.find((known) => known === status.reason);
  return (
    <div data-testid="license-problem" className="stack-sm">
      {status.previousTier ? (
        <p>
          {t('licenseNotice.previousTier', { tier: status.tier, previous: status.previousTier })}
        </p>
      ) : null}
      {reason ? <p>{t(`licenseNotice.reason.${reason}`)}</p> : null}
      {status.fix ? (
        <>
          <p className="caption break-all">{t('licenseNotice.file', { file: status.fix.file })}</p>
          <HostStepCommand
            step={{
              ...status.fix,
              shell: status.fix.shell === 'powershell-admin' ? 'powershell-admin' : 'posix',
            }}
            reason={reason === 'unreadable' ? t('licenseNotice.inspect') : t('licenseNotice.run')}
            testId="license-fix"
          />
        </>
      ) : null}
    </div>
  );
}

export function LicenseNotice(): JSX.Element | null {
  const { status } = useLicense();
  if (
    status === null ||
    !hasLicenseProblem(status) ||
    (status.reason === 'trialExpired' && !status.previousTier)
  ) {
    return null;
  }
  return (
    <div
      data-testid="license-notice"
      role="alert"
      className={cn(
        spacing.pad.sm,
        radius.lg,
        'mb-default border border-status-error/40 bg-status-error/10 body-small',
      )}
    >
      <LicenseProblem status={status} />
      <KeptHistory status={status} />
    </div>
  );
}
