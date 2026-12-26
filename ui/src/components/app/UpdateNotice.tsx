/**
 * The update-available notice (S-U1, ADR-0037). It shows only while updates
 * are not off and the last check found a newer release, so an install that
 * chose off never sees it. Every role sees the version and the
 * release notes; only an admin gets Install, as the API enforces. Install asks
 * the root-owned updater to run and does not wait for it: the notice then says
 * the request is waiting, and later shows the outcome the updater recorded.
 */

import { Button } from '@mustardseednetworks/ui-shared/Button';
import type { JSX } from 'react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useRole } from '../../contexts/RoleContext';
import { useUpdateActions, useUpdateState } from '../../hooks/useUpdate';
import { cn, layout, radius, spacing } from '../../styles/theme';
import { UpdateLastAttempt } from '../settings/sections/UpdateLastAttempt';
import { UpdaterDown } from '../settings/sections/UpdaterDown';
import { ApiActionError, useApiActionError } from '../ui/ApiActionError';

export function UpdateNotice(): JSX.Element | null {
  const { t } = useTranslation('settings');
  const { isAdmin } = useRole();
  const { data: state } = useUpdateState();
  const { install } = useUpdateActions();
  const [busy, setBusy] = useState(false);
  const action = useApiActionError([]);

  const availability = state?.availability;
  if (
    state === undefined ||
    state.settings.mode === 'off' ||
    !availability?.available ||
    !availability.latest
  ) {
    return null;
  }

  return (
    <div
      data-testid="update-notice"
      role="status"
      className={cn(
        spacing.pad.sm,
        radius.lg,
        'border border-status-info/40 bg-status-info/10 body-small stack',
      )}
    >
      <div className={cn(layout.inline.default, 'flex-wrap justify-between')}>
        <span data-testid="update-notice-version">
          {t('update.available', {
            latest: availability.latest,
            running: availability.running,
          })}
        </span>
        <div className={layout.inline.default}>
          {availability.notesUrl ? (
            <a
              data-testid="update-notes-link"
              href={availability.notesUrl}
              target="_blank"
              rel="noopener noreferrer"
              className="underline"
            >
              {t('update.releaseNotes')}
            </a>
          ) : null}
          {isAdmin ? (
            <Button
              variant="primary"
              size="sm"
              data-testid="update-install"
              disabled={busy || state.requestPending || state.runActive}
              onClick={(): void => {
                setBusy(true);
                void action.run(install).finally(() => setBusy(false));
              }}
            >
              {busy ? t('update.installing') : t('update.install')}
            </Button>
          ) : null}
        </div>
      </div>
      {state.requestPending ? (
        <p data-testid="update-request-pending" className="caption">
          {t('update.requestPending')}
        </p>
      ) : null}
      {state.runActive ? (
        <p data-testid="update-run-active" className="caption text-status-warning">
          {t('update.runActive')}
        </p>
      ) : null}
      <UpdateLastAttempt
        attempt={state.lastAttempt}
        undone={state.undone}
        data-testid="update-notice-last-attempt"
      />
      {isAdmin && state.updater ? (
        <UpdaterDown down={state.updater} testId="update-notice-updater" />
      ) : null}
      <ApiActionError error={action.error} data-testid="update-install-error" />
    </div>
  );
}
