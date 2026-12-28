/**
 * A license that grants nothing, or a run on a lower edition than the last
 * one, on every page (#4408): without it Seed runs as Free and only the
 * missing features show. The last 30 days of a license are said there too, and
 * until the last 7 that can be closed for this browser session. A trial that
 * ended is news once, on the first run after it, and a host without licensing
 * only if it ran on a higher edition; Settings > License keeps saying so.
 */

import { Button } from '@mustardseednetworks/ui-shared/Button';
import { X } from 'lucide-react';
import { type JSX, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { type LicenseStatus, useLicense } from '../../contexts/LicenseContext';
import { useLicenseStep } from '../../hooks/useUpgradeHint';
import { cn, radius, spacing } from '../../styles/theme';
import { HostStepCommand } from '../ui/HostStepCommand';

/** From here on the notice is an alert. */
const LAST_DAYS = 7;

/** Holds the end of the license whose notice was closed: another one gets its own. */
const CLOSED_KEY = 'seed-license-notice-closed';

/** Date and time in the browser's zone: a license ends at that moment, not with the day. */
export function licenseDate(iso: string, language: string): string {
  return new Date(iso).toLocaleString(language, { dateStyle: 'medium', timeStyle: 'short' });
}

/** Reasons that are on every page only after a run on a higher edition. */
const NEWS_ONCE: ReadonlySet<LicenseStatus['reason']> = new Set<LicenseStatus['reason']>([
  'trialExpired',
  'unavailable',
]);

/** Reasons whose next step is a sentence and not a command on the host. */
const WITHOUT_COMMAND: ReadonlySet<LicenseStatus['reason']> = new Set<LicenseStatus['reason']>([
  'expired',
  'withdrawn',
  'newerVersion',
  'trialStart',
]);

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
            date: licenseDate(status.historyUntil, i18n.language),
          })
        : t('licenseNotice.historyHeld')}
    </p>
  );
}

/**
 * What is wrong with the license, the file, and the command that fixes it. Once
 * a license is saved in Settings, only a restart is left to do.
 */
export function LicenseProblem({ status }: { status: LicenseStatus }): JSX.Element {
  const { t, i18n } = useTranslation('common');
  const step = useLicenseStep();
  const { reason } = status;
  return (
    <div data-testid="license-problem" className="stack-sm">
      {status.previousTier ? (
        <p>
          {t('licenseNotice.previousTier', { tier: status.tier, previous: status.previousTier })}
        </p>
      ) : null}
      {reason ? (
        <p>
          {reason === 'expired' && status.expiresAt
            ? t('licenseNotice.reason.expired', {
                date: licenseDate(status.expiresAt, i18n.language),
              })
            : t(`licenseNotice.reason.${reason === 'expired' ? 'expiredNoDate' : reason}`)}
        </p>
      ) : null}
      {reason === 'expired' && !status.restartFor ? (
        <p data-testid="license-renew">{step('renewHint')}</p>
      ) : null}
      {reason === 'withdrawn' && !status.restartFor ? (
        <p data-testid="license-new-key">{step('newKeyHint')}</p>
      ) : null}
      {reason === 'newerVersion' && !status.restartFor ? (
        <p data-testid="license-newer">{step('newerVersionHint')}</p>
      ) : null}
      {reason === 'trialStart' && !status.restartFor ? (
        <p data-testid="license-clock">{step('clockHint')}</p>
      ) : null}
      {status.fix && !WITHOUT_COMMAND.has(reason) && !status.restartFor ? (
        <>
          {status.fix.file ? (
            <p className="caption break-all">
              {t('licenseNotice.file', { file: status.fix.file })}
            </p>
          ) : null}
          <HostStepCommand
            step={{
              ...status.fix,
              shell: status.fix.shell === 'powershell-admin' ? 'powershell-admin' : 'posix',
            }}
            reason={
              reason === 'unreadable' || reason === 'unavailable'
                ? t('licenseNotice.inspect')
                : t('licenseNotice.run')
            }
            testId="license-fix"
          />
        </>
      ) : null}
    </div>
  );
}

/** The end of a license that still works, in its last 30 days. */
export function LicenseEnding({ status }: { status: LicenseStatus }): JSX.Element | null {
  const { t, i18n } = useTranslation('common');
  const step = useLicenseStep();
  if (!status.daysLeft || !status.expiresAt) {
    return null;
  }
  return (
    <div data-testid="license-ending" className="stack-sm">
      <p>
        {t('licenseNotice.ending', {
          count: status.daysLeft,
          date: licenseDate(status.expiresAt, i18n.language),
        })}
      </p>
      {status.restartFor ? null : <p>{step('renewHint')}</p>}
    </div>
  );
}

export function LicenseNotice(): JSX.Element | null {
  const { t } = useTranslation('common');
  const { status } = useLicense();
  const step = useLicenseStep();
  const [closed, setClosed] = useState(() => sessionStorage.getItem(CLOSED_KEY));
  if (status === null) {
    return null;
  }
  const problem =
    hasLicenseProblem(status) && (!NEWS_ONCE.has(status.reason) || Boolean(status.previousTier));
  if (!(problem || status.daysLeft)) {
    return null;
  }
  const urgent = problem || Number(status.daysLeft) <= LAST_DAYS;
  const end = urgent || status.restartFor ? undefined : status.expiresAt;
  if (end && closed === end) {
    return null;
  }
  return (
    <div
      data-testid="license-notice"
      role={urgent ? 'alert' : 'status'}
      className={cn(
        spacing.pad.sm,
        radius.lg,
        'flex items-start gap-default border body-small',
        urgent
          ? 'border-status-error/40 bg-status-error/10'
          : 'border-status-warning/40 bg-status-warning/10',
      )}
    >
      <div className="min-w-0 flex-1">
        {problem ? <LicenseProblem status={status} /> : null}
        <LicenseEnding status={status} />
        {status.restartFor ? (
          <p data-testid="license-saved">{step('restartFor', { edition: status.restartFor })}</p>
        ) : null}
        <KeptHistory status={status} />
      </div>
      {end ? (
        <Button
          variant="ghost"
          size="sm"
          iconOnly
          icon={<X className="h-4 w-4" aria-hidden="true" />}
          onClick={() => {
            sessionStorage.setItem(CLOSED_KEY, end);
            setClosed(end);
          }}
          aria-label={t('licenseNotice.close')}
          className="-my-1"
        />
      ) : null}
    </div>
  );
}
