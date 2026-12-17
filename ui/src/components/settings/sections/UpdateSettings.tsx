/**
 * UpdateSettings Component
 *
 * Purpose: the opt-in in-place update (S-U1, ADR-0037). Both settings start
 * off, and while they are off Seed makes no update request, so the section
 * says that first. Every role sees the state; only an admin can change it, as
 * the API enforces. Each toggle saves at once. Installing updates automatically
 * needs checking on, so that toggle is disabled until checking is on, and
 * turning checking off turns both off.
 */

import { CollapsibleSection } from '@mustardseednetworks/ui-shared/CollapsibleSection';
import { Toggle } from '@mustardseednetworks/ui-shared/Toggle';
import type { JSX } from 'react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useRole } from '../../../contexts/RoleContext';
import { useUpdateActions, useUpdateState } from '../../../hooks/useUpdate';
import { button as buttonTokens, cn, icon as iconTokens, layout } from '../../../styles/theme';
import type { UpdateResponse } from '../../../types/generated/update-response';
import { ApiActionError, useApiActionError } from '../../ui/ApiActionError';
import { RefreshCw } from '../../ui/Icons';
import { UpdateLastAttempt } from './UpdateLastAttempt';

function CheckResult({ state }: { state: UpdateResponse }): JSX.Element | null {
  const { t } = useTranslation('settings');
  const { availability } = state;
  if (!state.settings.check) {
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
  const { saveSettings, checkNow } = useUpdateActions();
  const [busy, setBusy] = useState(false);
  const action = useApiActionError([]);
  const state = query.data;

  const run = async (change: () => Promise<UpdateResponse>): Promise<void> => {
    setBusy(true);
    await action.run(change);
    setBusy(false);
  };

  const setCheck = (check: boolean): void => {
    void run(() =>
      saveSettings({
        check,
        automatic: check && (state?.settings.automatic ?? false),
      }),
    );
  };
  const setAutomatic = (automatic: boolean): void => {
    void run(() => saveSettings({ check: true, automatic }));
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

        <Toggle
          data-testid="update-check-toggle"
          checked={state?.settings.check ?? false}
          onChange={setCheck}
          label={t('update.check')}
          description={t('update.checkHelp')}
          disabled={!isAdmin || state === undefined || busy}
        />
        <Toggle
          data-testid="update-automatic-toggle"
          checked={state?.settings.automatic ?? false}
          onChange={setAutomatic}
          label={t('update.automatic')}
          description={t('update.automaticHelp')}
          disabled={!isAdmin || state === undefined || busy || !state.settings.check}
        />
        {isAdmin ? null : (
          <p data-testid="update-admin-only" className="caption text-text-muted">
            {t('update.adminOnly')}
          </p>
        )}

        {state ? (
          <>
            {state.settings.check ? (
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

        {isAdmin && state?.settings.check ? (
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
      </div>
    </CollapsibleSection>
  );
}
