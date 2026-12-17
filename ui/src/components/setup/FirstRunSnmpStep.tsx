/**
 * FirstRunSnmpStep — the second step of first-run setup (#2722, #2674).
 *
 * Discovery reads its SNMP credentials from the encrypted vault and re-reads
 * it per scan (`internal/discovery/snmp_credentials.go`), so a community
 * saved here is used by the next sweep without a restart. Until one exists
 * the sweep finds hosts it cannot identify, which is what a fresh install
 * looks like to an operator.
 *
 * The field ships empty. Suggesting `public` would put a credential nobody
 * chose on the wire, which is the default-credential rule in another form.
 * Skipping is a first-class answer: setup must not become a gate in front of
 * the product because one optional secret is unavailable.
 */

import { FormField } from '@mustardseednetworks/ui-shared/FormField';
import { Input } from '@mustardseednetworks/ui-shared/Input';
import { KeyRound } from 'lucide-react';
import type React from 'react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api } from '../../api';
import { LogComponents, logger } from '../../lib/logger';
import { button, card, cn, layout, spacing } from '../../styles/theme';
import { ApiActionError, useApiActionError } from '../ui/ApiActionError';

interface FirstRunSnmpStepProps {
  /** Leaves setup — called once the operator has saved or skipped. */
  onDone: () => void;
}

// The vault entry's name. A slug rather than a sentence: it is stored
// server-side and read back by every operator afterwards, so it must not
// change with whoever's locale happened to run setup.
const CREDENTIAL_NAME = 'discovery-first-run';

export function FirstRunSnmpStep({ onDone }: FirstRunSnmpStepProps): React.JSX.Element {
  const { t } = useTranslation('setup');
  const [community, setCommunity] = useState('');
  // Stays until the community is edited, so the reason is readable while fixing it.
  const saveAction = useApiActionError([community]);
  const [isSaving, setIsSaving] = useState(false);

  const handleSave = async (): Promise<void> => {
    const trimmed = community.trim();
    if (trimmed === '') {
      onDone();
      return;
    }

    setIsSaving(true);
    const result = await saveAction.run(() =>
      api.post('/api/v1/device-credentials', {
        name: CREDENTIAL_NAME,
        community: trimmed,
      }),
    );
    setIsSaving(false);
    if (!result.ok) {
      // The secret never reaches the log line, only that the save failed.
      logger.error(LogComponents.SETUP, 'First-run SNMP credential save failed', null, {
        code: result.error.code,
        requestId: result.error.requestId,
      });
      return;
    }
    logger.info(LogComponents.SETUP, 'First-run SNMP credential saved');
    onDone();
  };

  return (
    <div className={cn('min-h-screen bg-surface-base', layout.flex.center, 'pad')}>
      <div className="w-full max-w-md">
        <div className={cn('text-center', spacing.margin.bottom.sectionLg)}>
          <div className="w-16 h-16 mx-auto flex-center rounded-2xl bg-brand-primary text-on-brand">
            <KeyRound className="w-8 h-8" />
          </div>
          <h1 className={cn('heading-2', spacing.margin.top.heading)}>{t('snmp.title')}</h1>
          <p className={cn('body-small', spacing.margin.top.inline)}>{t('snmp.subtitle')}</p>
        </div>

        <div className={cn(card.base, card.variant.default, card.padding.lg)}>
          <div className={spacing.margin.bottom.content}>
            <FormField id="setup-snmp-community" label={t('snmp.label')} hint={t('snmp.help')}>
              {(control) => (
                <Input
                  {...control}
                  type="password"
                  autoComplete="off"
                  value={community}
                  onChange={(e): void => setCommunity(e.target.value)}
                  placeholder={t('snmp.placeholder')}
                />
              )}
            </FormField>
          </div>

          <ApiActionError
            error={saveAction.error}
            onRetry={(): void => {
              void handleSave();
            }}
            className={spacing.margin.bottom.content}
            data-testid="setup-snmp-action-error"
          />

          <div className="stack-sm">
            <button
              type="button"
              disabled={isSaving}
              onClick={(): void => {
                void handleSave();
              }}
              className={cn(button.base, button.variant.primary, button.size.md, 'w-full')}
            >
              {isSaving ? t('snmp.buttons.saving') : t('snmp.buttons.save')}
            </button>
            <button
              type="button"
              onClick={onDone}
              className={cn(button.base, button.variant.secondary, button.size.md, 'w-full')}
            >
              {t('snmp.buttons.skip')}
            </button>
          </div>

          <p className={cn('caption text-text-muted text-center', spacing.margin.top.inline)}>
            {t('snmp.later')}
          </p>
        </div>
      </div>
    </div>
  );
}

export default FirstRunSnmpStep;
