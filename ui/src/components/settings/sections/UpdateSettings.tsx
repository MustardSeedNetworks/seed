/**
 * UpdateSettings Component
 *
 * Purpose: the in-place update (S-U1, ADR-0037), one choice of three. Off
 * makes no update request at all (the air-gapped choice); Check looks for a
 * newer release and shows it here with its notes; Automatic also installs it
 * once a day. Every role sees the state; only an admin can change it, read
 * the notes or roll back, as the API enforces. The choice saves at once.
 */

import { Button } from '@mustardseednetworks/ui-shared/Button';
import { CollapsibleSection } from '@mustardseednetworks/ui-shared/CollapsibleSection';
import { RadioGroup } from '@mustardseednetworks/ui-shared/RadioGroup';
import { useLocale } from '@mustardseednetworks/ui-shared/useLocale';
import type { JSX } from 'react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useRole } from '../../../contexts/RoleContext';
import { type UpdateMode, useUpdateActions, useUpdateState } from '../../../hooks/useUpdate';
import { cn, icon as iconTokens, layout } from '../../../styles/theme';
import type { UpdateAttempt, UpdateResponse } from '../../../types/generated/update-response';
import { ApiActionError, useApiActionError } from '../../ui/ApiActionError';
import { RefreshCw } from '../../ui/Icons';
import { UpdateChangelog } from './UpdateChangelog';
import { UpdateLastAttempt } from './UpdateLastAttempt';
import { UpdateRollback } from './UpdateRollback';
import { UpdaterDown } from './UpdaterDown';
import { UpdateUndone } from './UpdateUndone';

function isUpdateMode(value: string): value is UpdateMode {
  return value === 'off' || value === 'check' || value === 'automatic';
}

// The undone notice says the same and more, so the attempt that led to it, or
// that passed the release over since, is not repeated below it. Another copy that
// had the data is news that the notice does not have.
function attemptBesideUndone({ lastAttempt, undone }: UpdateResponse): UpdateAttempt | null {
  const told =
    lastAttempt?.cause !== 'in_use' &&
    (lastAttempt?.outcome === 'held' || lastAttempt?.cause !== undefined);
  return told && undone !== null && lastAttempt?.to === undone.version ? null : lastAttempt;
}

function CheckResult({ state }: { state: UpdateResponse }): JSX.Element | null {
  const { t } = useTranslation('settings');
  const locale = useLocale();
  const { availability } = state;
  if (state.settings.mode === 'off') {
    return null;
  }
  if (availability === null) {
    return (
      <p data-testid="update-check-result" className="caption text-text-muted">
        {t('update.neverChecked')}
      </p>
    );
  }
  const time = new Date(availability.checkedAt).toLocaleString(locale);
  let text = t('update.current', { time, running: availability.running });
  if (availability.failed) {
    text = availability.error
      ? t('update.checkFailed', { time, reason: availability.error })
      : `${t('update.checkFailedNoReason', { time })} ${t('update.detailsForAdmin')}`;
  } else if (availability.available && availability.latest) {
    text = t('update.availableAt', { time, latest: availability.latest });
  }
  return (
    <p
      data-testid="update-check-result"
      className={cn('caption', availability.failed ? 'text-status-error' : 'text-text-muted')}
    >
      {text}
    </p>
  );
}

export function UpdateSettings(): JSX.Element {
  const { t } = useTranslation('settings');
  const { isAdmin } = useRole();
  const query = useUpdateState();
  const { setMode, checkNow, install } = useUpdateActions();
  const [busy, setBusy] = useState(false);
  const action = useApiActionError([]);
  const state = query.data;
  const callsOut = state !== undefined && state.settings.mode !== 'off';
  const latest = state?.availability?.available ? state.availability.latest : undefined;

  const run = async (change: () => Promise<UpdateResponse>): Promise<void> => {
    setBusy(true);
    await action.run(change);
    setBusy(false);
  };

  return (
    <CollapsibleSection
      title={
        <div className={layout.inline.default}>
          <RefreshCw className={iconTokens.size.sm} />
          <span>{t('sections.update')}</span>
        </div>
      }
      defaultOpen={true}
      data-testid="update-section"
    >
      <div className="stack">
        <p className="body-small text-text-muted">{t('update.description')}</p>

        {query.isError ? (
          <p role="alert" data-testid="update-load-error" className="body-small text-status-error">
            {t('update.loadFailed', { reason: query.error.message })}
          </p>
        ) : null}

        <RadioGroup
          label={t('update.mode.label')}
          name="update-mode"
          data-testid="update-mode"
          value={state?.settings.mode ?? ''}
          disabled={!isAdmin || state === undefined || busy}
          onValueChange={(mode): void => {
            if (isUpdateMode(mode)) {
              void run(() => setMode(mode));
            }
          }}
          options={[
            {
              value: 'off',
              label: t('update.mode.off'),
              description: t('update.mode.offHelp'),
              'data-testid': 'update-mode-off',
            },
            {
              value: 'check',
              label: t('update.mode.check'),
              description: t('update.mode.checkHelp'),
              'data-testid': 'update-mode-check',
            },
            {
              value: 'automatic',
              label: t('update.mode.automatic'),
              description: t('update.mode.automaticHelp'),
              'data-testid': 'update-mode-automatic',
            },
          ]}
        />
        {isAdmin ? null : (
          <p data-testid="update-admin-only" className="caption text-text-muted">
            {t('update.adminOnly')}
          </p>
        )}

        {state ? (
          <>
            {callsOut ? (
              <p data-testid="update-source" className="caption text-text-muted">
                {state.settings.source === 'own'
                  ? t('update.sourceOwn')
                  : t('update.source', { source: state.settings.source || 'github' })}
              </p>
            ) : null}
            <CheckResult state={state} />
            {state.undone ? (
              <UpdateUndone
                undone={state.undone}
                mode={state.settings.mode}
                action={
                  isAdmin && latest === state.undone.version ? (
                    <Button
                      variant="secondary"
                      size="sm"
                      data-testid="undone-update-install"
                      disabled={busy || state.requestPending || state.runActive}
                      onClick={(): void => {
                        void run(install);
                      }}
                    >
                      {t('update.install')}
                    </Button>
                  ) : null
                }
              />
            ) : null}
            <UpdateLastAttempt
              attempt={attemptBesideUndone(state)}
              undone={state.undone}
              data-testid="update-last-attempt"
            />
          </>
        ) : null}

        <ApiActionError error={action.error} data-testid="update-error" />

        {isAdmin && callsOut ? (
          <div className={layout.inline.default}>
            <Button
              variant="secondary"
              size="sm"
              data-testid="update-check-now"
              disabled={busy}
              onClick={(): void => {
                void run(checkNow);
              }}
            >
              {busy ? t('update.checking') : t('update.checkNow')}
            </Button>
          </div>
        ) : null}

        {callsOut && latest ? (
          <UpdateChangelog target={latest} notesUrl={state.availability?.notesUrl} />
        ) : null}

        {state?.rollback && state.updater ? (
          <UpdaterDown down={state.updater} testId="update-rollback-updater" />
        ) : null}

        {isAdmin && state?.rollback ? (
          <UpdateRollback
            point={state.rollback}
            busy={busy || state.requestPending || state.runActive}
          />
        ) : null}
      </div>
    </CollapsibleSection>
  );
}
