/**
 * Settings > Account > License: start the trial or enter a key (D-SEED-240),
 * as `seed license` does on the host. Seed fixes its edition when it starts, so
 * what is saved here waits for a restart, which is offered next to it.
 */

import { Button } from '@mustardseednetworks/ui-shared/Button';
import { FormField } from '@mustardseednetworks/ui-shared/FormField';
import { Input } from '@mustardseednetworks/ui-shared/Input';
import { type JSX, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api } from '../../../api/client';
import { type LicenseStatus, useLicense } from '../../../contexts/LicenseContext';
import { useRole } from '../../../contexts/RoleContext';
import type { LicenseActivateRequest } from '../../../types/generated/license-activate-request';
import type { LicenseSavedResponse } from '../../../types/generated/license-saved-response';
import { hasLicenseProblem } from '../../app/LicenseNotice';
import { ApiActionError, useApiActionError } from '../../ui/ApiActionError';
import { RestartSeedButton } from './RestartSeedButton';

export function LicenseChange({ status }: { status: LicenseStatus }): JSX.Element {
  const { t } = useTranslation('settings');
  const { isAdmin } = useRole();
  const { refresh } = useLicense();
  const [key, setKey] = useState('');
  const [saving, setSaving] = useState<'trial' | 'key' | null>(null);
  const action = useApiActionError([key]);

  if (!isAdmin) {
    return <p className="text-text-muted">{t('license.adminOnly')}</p>;
  }

  const save = async (what: 'trial' | 'key'): Promise<void> => {
    setSaving(what);
    const result = await action.run(() =>
      what === 'trial'
        ? api.post<LicenseSavedResponse>('/api/v1/license/trial', {})
        : api.post<LicenseSavedResponse>('/api/v1/license/activate', {
            licenseKey: key.trim(),
          } satisfies LicenseActivateRequest),
    );
    if (result.ok) {
      setKey('');
      await refresh();
    }
    setSaving(null);
  };

  return (
    <div className="stack">
      {status.restartFor ? (
        <div className="stack-sm" role="status" data-testid="license-restart">
          <p>{t('license.restartFor', { edition: status.restartFor })}</p>
          <RestartSeedButton />
        </div>
      ) : null}
      {status.activated || status.restartFor || hasLicenseProblem(status) ? null : (
        <div className="stack-sm">
          <p className="text-text-muted">{t('license.trialWhat')}</p>
          <Button
            size="sm"
            loading={saving === 'trial'}
            disabled={saving !== null}
            onClick={() => void save('trial')}
            data-testid="license-trial"
          >
            {t('license.startTrial')}
          </Button>
        </div>
      )}
      <form
        className="stack-sm"
        onSubmit={(event) => {
          event.preventDefault();
          void save('key');
        }}
      >
        <FormField label={t('license.key')} hint={t('license.keyHelp')} id="license-key">
          {(control) => (
            <Input
              {...control}
              value={key}
              onChange={(event) => setKey(event.target.value)}
              autoComplete="off"
              spellCheck={false}
              placeholder="MSN1."
              data-testid="license-key"
            />
          )}
        </FormField>
        <Button
          type="submit"
          size="sm"
          loading={saving === 'key'}
          disabled={saving !== null || key.trim() === ''}
          data-testid="license-save"
        >
          {t('license.save')}
        </Button>
      </form>
      <ApiActionError error={action.error} data-testid="license-error" />
    </div>
  );
}
