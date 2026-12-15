/**
 * The outcome of the last update attempt, as `seed update` recorded it. Shared
 * by the settings section and the update-available notice.
 */

import type { JSX } from 'react';
import { useTranslation } from 'react-i18next';
import { cn } from '../../../styles/theme';
import type { UpdateAttempt } from '../../../types/generated/update-response';

const FAILED: ReadonlySet<UpdateAttempt['outcome']> = new Set(['failed', 'rolled_back']);

interface UpdateLastAttemptProps {
  attempt: UpdateAttempt | null;
  'data-testid': string;
}

export function UpdateLastAttempt({
  attempt,
  'data-testid': testId,
}: UpdateLastAttemptProps): JSX.Element | null {
  const { t } = useTranslation('settings');
  if (attempt === null) {
    return null;
  }
  const time = new Date(attempt.at).toLocaleString();
  const outcome = t(`update.outcome.${attempt.outcome}`, {
    to: attempt.to ?? '',
  });
  return (
    <p
      data-testid={testId}
      data-outcome={attempt.outcome}
      className={cn(
        'caption',
        FAILED.has(attempt.outcome) ? 'text-status-error' : 'text-text-muted',
      )}
    >
      {attempt.error
        ? t('update.lastAttemptError', { time, outcome, reason: attempt.error })
        : t('update.lastAttempt', { time, outcome })}
    </p>
  );
}
