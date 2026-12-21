/**
 * SetupEoxStep: the admin's answer to the opt-in EoX feed (P-D9, UI-SEED-47,
 * #3460), the last product step of the first-run wizard.
 *
 * The feed is off until an admin turns it on, and "no" is the default answer
 * (owner 2026-10-14), so the question opens on Off and saving it unchanged
 * records that answer. Skipping saves nothing: the feed stays off and Settings
 * shows the question as not decided. A feed that is already answered, or that
 * cannot be read, is not asked here; setup must not stall on an optional
 * question.
 */

import type React from 'react';
import { useEffect } from 'react';
import { useTranslation } from 'react-i18next';
import { useLifecycleFeed } from '../../hooks/useLifecycleFeed';
import { LogComponents, logger } from '../../lib/logger';
import { button, cn } from '../../styles/theme';
import { EoxFeedFields } from '../settings/sections/EoxFeedFields';
import { ApiActionError } from '../ui/ApiActionError';

interface SetupEoxStepProps {
  /** Moves on, once the admin has answered or skipped. */
  onDone: () => void;
}

export function SetupEoxStep({ onDone }: SetupEoxStepProps): React.JSX.Element {
  const { t } = useTranslation('setup');
  const { t: tSettings } = useTranslation('settings');
  const { stored, draft, setDraft, status, error, failure, save } = useLifecycleFeed();
  const loadFailed = stored === null && error !== '';

  useEffect((): void => {
    if (loadFailed) {
      logger.warn(LogComponents.SETUP, 'EoX feed setting unreadable; question left to Settings', {
        error,
      });
      onDone();
    } else if (stored !== null && stored.choice !== 'unanswered') {
      onDone();
    }
  }, [loadFailed, stored, error, onDone]);

  // A saved answer makes the feed answered, and the effect above moves on.
  const handleSave = async (): Promise<void> => {
    if (await save()) {
      logger.info(LogComponents.SETUP, 'First-run EoX feed answered', { choice: draft.choice });
    }
  };

  return (
    <div data-testid="setup-eox-step" className="stack">
      <p className="body-small text-text-secondary">{t('eox.subtitle')}</p>
      <p className="body-small text-text-muted">{tSettings('eoxFeed.description')}</p>

      <EoxFeedFields stored={stored} draft={draft} setDraft={setDraft} />

      <ApiActionError error={failure} data-testid="setup-eox-action-error" />

      <div className="flex flex-wrap gap-3">
        <button
          type="button"
          data-testid="setup-eox-save"
          disabled={stored === null || status === 'saving'}
          onClick={(): void => {
            void handleSave();
          }}
          className={cn(button.base, button.variant.primary, button.size.md)}
        >
          {status === 'saving' ? t('eox.buttons.saving') : t('eox.buttons.save')}
        </button>
        <button
          type="button"
          data-testid="setup-eox-skip"
          onClick={onDone}
          className={cn(button.base, button.variant.secondary, button.size.md)}
        >
          {t('eox.buttons.skip')}
        </button>
      </div>

      <p className="caption text-text-muted">{t('eox.later')}</p>
    </div>
  );
}
