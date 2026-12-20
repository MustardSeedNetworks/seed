/**
 * UpdateSettings Component
 *
 * Purpose: the in-place update (S-U1, ADR-0037), one choice of three. Off
 * makes no update request at all (the air-gapped choice); Check looks for a
 * newer release and shows it here with its notes; Automatic also installs it
 * once a day. Every role sees the state; only an admin can change it, read
 * the notes or roll back, as the API enforces. The choice saves at once.
 */

import { CollapsibleSection } from '@mustardseednetworks/ui-shared/CollapsibleSection';
import { RadioGroup } from '@mustardseednetworks/ui-shared/RadioGroup';
import type { JSX } from 'react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useRole } from '../../../contexts/RoleContext';
import { type UpdateMode, useUpdateActions, useUpdateState } from '../../../hooks/useUpdate';
import { button as buttonTokens, cn, icon as iconTokens, layout } from '../../../styles/theme';
import type { UpdateResponse } from '../../../types/generated/update-response';
import { ApiActionError, useApiActionError } from '../../ui/ApiActionError';
import { RefreshCw } from '../../ui/Icons';
import { UpdateChangelog } from './UpdateChangelog';
import { UpdateLastAttempt } from './UpdateLastAttempt';
import { UpdateRollback } from './UpdateRollback';

function isUpdateMode(value: string): value is UpdateMode {
  return value === 'off' || value === 'check' || value === 'automatic';
}

function CheckResult({ state }: { state: UpdateResponse }): JSX.Element | null {
  const { t } = useTranslation('settings');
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
  const time = new Date(availability.checkedAt).toLocaleString();
  let text = t('update.current', { time, running: availability.running });
  if (availability.error) {
    text = t('update.checkFailed', { time, reason: availability.error });
  } else if (availability.available && availability.latest) {
    text = t('update.availableAt', { time, latest: availability.latest });
  }
  return (
    <p
      data-testid="update-check-result"
      className={cn('caption', availability.error ? 'text-status-error' : 'text-text-muted')}
    >
      {text}
    </p>
  );
}

export function UpdateSettings(): JSX.Element {
  const { t } = useTranslation('settings');
  const { isAdmin } = useRole();
  const query = useUpdateState();
  const { setMode, checkNow } = useUpdateActions();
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
                {t('update.source', {
                  source: state.settings.source || 'github',
                })}
              </p>
            ) : null}
            <CheckResult state={state} />
            <UpdateLastAttempt attempt={state.lastAttempt} data-testid="update-last-attempt" />
          </>
        ) : null}

        <ApiActionError error={action.error} data-testid="update-error" />

        {isAdmin && callsOut ? (
          <div className={layout.inline.default}>
            <button
              type="button"
              data-testid="update-check-now"
              disabled={busy}
              onClick={(): void => {
                void run(checkNow);
              }}
              className={cn(
                buttonTokens.base,
                buttonTokens.variant.secondary,
                buttonTokens.size.sm,
              )}
            >
              {busy ? t('update.checking') : t('update.checkNow')}
            </button>
          </div>
        ) : null}

        {isAdmin && callsOut && latest ? (
          <UpdateChangelog target={latest} notesUrl={state.availability?.notesUrl} />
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
