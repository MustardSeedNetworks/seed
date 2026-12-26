/**
 * The newer release whose update failed here and was undone: why, and when
 * automatic updates try it again. Every role sees it. The last lines that
 * release logged are read only for an admin, as the API enforces.
 */

import {
  type UndoneUpdateCause,
  type UndoneUpdateMode,
  UndoneUpdateNotice,
} from '@mustardseednetworks/ui-shared/UndoneUpdateNotice';
import { useLocale } from '@mustardseednetworks/ui-shared/useLocale';
import type { JSX, ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { useRole } from '../../../contexts/RoleContext';
import { loadUndoneLog } from '../../../hooks/useUpdate';
import { formatRoom } from '../../../lib/formatRoom';
import type { UndoneUpdate } from '../../../types/generated/update-response';

interface UpdateUndoneProps {
  undone: UndoneUpdate;
  mode: UndoneUpdateMode;
  action?: ReactNode;
}

export function UpdateUndone({ undone, mode, action }: UpdateUndoneProps): JSX.Element {
  const { t } = useTranslation('settings');
  const { isAdmin } = useRole();
  const locale = useLocale();
  const { version } = undone;
  const time = new Date(undone.at).toLocaleString(locale);
  const until = undone.until ? new Date(undone.until).toLocaleString(locale) : '';
  const causes: Record<UndoneUpdateCause, string> = {
    start_limit: t('update.undone.cause.start_limit', { version }),
    start_silent: t('update.undone.cause.start_silent', { version }),
    cut_short: t('update.undone.cause.cut_short', { version }),
    no_room: t('update.undone.cause.no_room', { version }),
    failed: t('update.undone.cause.failed', { version }),
  };
  return (
    <UndoneUpdateNotice
      undone={undone}
      mode={mode}
      labels={{
        title: t('update.undone.title', { version, time }),
        causes,
        waitsForNewer: t('update.undone.waitsForNewer', { version }),
        waitsForRoom: t('update.undone.waitsForRoom', {
          version,
          size: formatRoom(undone.room ?? 0, locale),
        }),
        waitsUntil: t('update.undone.waitsUntil', { version, until }),
        triedAgain: t('update.undone.triedAgain', { version }),
        onRequestOnly: t('update.undone.onRequestOnly', { version }),
        log: t('update.undone.log', { version }),
      }}
      loadLog={isAdmin ? loadUndoneLog : undefined}
      renderLogError={(error): ReactNode => (
        <p data-testid="undone-update-log-error">
          {t('update.undone.logFailed', {
            reason: error instanceof Error ? error.message : String(error),
          })}
        </p>
      )}
      action={action}
    />
  );
}
