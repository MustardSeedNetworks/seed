/**
 * The outcome of the last update attempt, as `seed update` recorded it. Shared
 * by the settings section and the update-available notice.
 */

import { useLocale } from '@mustardseednetworks/ui-shared/useLocale';
import type { TFunction } from 'i18next';
import type { JSX } from 'react';
import { useTranslation } from 'react-i18next';
import { cn } from '../../../styles/theme';
import type { UndoneUpdate, UpdateAttempt } from '../../../types/generated/update-response';

const FAILED: ReadonlySet<UpdateAttempt['outcome']> = new Set([
  'failed',
  'rolled_back',
  'rollback_refused',
]);

// One literal t() call per outcome, so the i18n checks see every key and a new
// outcome fails the type check until it has copy.
function outcomeText(
  t: TFunction<'settings'>,
  attempt: UpdateAttempt,
  undone: UndoneUpdate | null,
): string {
  const to = attempt.to ?? '';
  switch (attempt.outcome) {
    case 'installed':
      return t('update.outcome.installed', { to });
    case 'up_to_date':
      return t('update.outcome.up_to_date', { to });
    case 'rolled_back':
      return attempt.cause === undefined || attempt.cause === 'failed'
        ? t('update.outcome.rolled_back', { to })
        : t('update.outcome.undone', { to });
    case 'failed':
      if (attempt.cause === 'in_use') {
        return attempt.process
          ? t('update.outcome.in_use_process', { process: String(attempt.process) })
          : t('update.outcome.in_use');
      }
      return t('update.outcome.failed', { to });
    case 'run_active':
      return t('update.outcome.run_active', { to });
    case 'reverted':
      return t('update.outcome.reverted', { to });
    case 'rollback_refused':
      return t('update.outcome.rollback_refused');
    case 'held':
      return undone?.version === attempt.to
        ? t('update.outcome.heldUndone', { to })
        : t('update.outcome.held', { to });
    case 'unsettled':
      if (attempt.waiting) {
        return t('update.outcome.waiting', { to });
      }
      return attempt.cutShort
        ? t('update.outcome.cutShort', { to })
        : t('update.outcome.unsettled', { to });
  }
}

interface UpdateLastAttemptProps {
  attempt: UpdateAttempt | null;
  undone: UndoneUpdate | null;
  'data-testid': string;
}

export function UpdateLastAttempt({
  attempt,
  undone,
  'data-testid': testId,
}: UpdateLastAttemptProps): JSX.Element | null {
  const { t } = useTranslation('settings');
  const locale = useLocale();
  if (attempt === null) {
    return null;
  }
  const time = new Date(attempt.at).toLocaleString(locale);
  const outcome = outcomeText(t, attempt, undone);
  return (
    <p
      data-testid={testId}
      data-outcome={attempt.outcome}
      className={cn(
        'caption',
        FAILED.has(attempt.outcome) || attempt.cutShort ? 'text-status-error' : 'text-text-muted',
      )}
    >
      {attempt.error && attempt.cause !== 'in_use'
        ? t('update.lastAttemptError', { time, outcome, reason: attempt.error })
        : t('update.lastAttempt', { time, outcome })}
      {attempt.detailsHidden ? <span className="block"> {t('update.detailsForAdmin')}</span> : null}
    </p>
  );
}
