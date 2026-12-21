/**
 * SetupSnmpStep: the optional SNMP community discovery needs to identify what
 * it finds (#2722, #2674), a product step of the first-run wizard.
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
import type React from 'react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api } from '../../api';
import { LogComponents, logger } from '../../lib/logger';
import { button, cn } from '../../styles/theme';
import { ApiActionError, useApiActionError } from '../ui/ApiActionError';

interface SetupSnmpStepProps {
  /** Moves on, once the operator has saved or skipped. */
  onDone: () => void;
}

// The vault entry's name. A slug rather than a sentence: it is stored
// server-side and read back by every operator afterwards, so it must not
// change with whoever's locale happened to run setup.
const CREDENTIAL_NAME = 'discovery-first-run';

export function SetupSnmpStep({ onDone }: SetupSnmpStepProps): React.JSX.Element {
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
    <div data-testid="setup-snmp-step" className="stack">
      <p className="body-small text-text-secondary">{t('snmp.subtitle')}</p>
      <FormField id="setup-snmp-community" label={t('snmp.label')} hint={t('snmp.help')}>
        {(control) => (
          <Input
            {...control}
            type="password"
            autoComplete="off"
            data-testid="setup-snmp-community"
            value={community}
            onChange={(e): void => setCommunity(e.target.value)}
            placeholder={t('snmp.placeholder')}
          />
        )}
      </FormField>

      <ApiActionError
        error={saveAction.error}
        onRetry={(): void => {
          void handleSave();
        }}
        data-testid="setup-snmp-action-error"
      />

      <div className="flex flex-wrap gap-3">
        <button
          type="button"
          data-testid="setup-snmp-save"
          disabled={isSaving}
          onClick={(): void => {
            void handleSave();
          }}
          className={cn(button.base, button.variant.primary, button.size.md)}
        >
          {isSaving ? t('snmp.buttons.saving') : t('snmp.buttons.save')}
        </button>
        <button
          type="button"
          data-testid="setup-snmp-skip"
          onClick={onDone}
          className={cn(button.base, button.variant.secondary, button.size.md)}
        >
          {t('snmp.buttons.skip')}
        </button>
      </div>

      <p className="caption text-text-muted">{t('snmp.later')}</p>
    </div>
  );
}
