/**
 * Settings > Account > License: start the trial or enter a key (D-SEED-240),
 * as `seed license` does on the host. Seed fixes its edition when it starts, so
 * what is saved here waits for a restart, which is offered next to it.
 */

import { toApiError } from '@mustardseednetworks/auth-ui/errors';
import { Button } from '@mustardseednetworks/ui-shared/Button';
import { FormField } from '@mustardseednetworks/ui-shared/FormField';
import { Input } from '@mustardseednetworks/ui-shared/Input';
import { Modal } from '@mustardseednetworks/ui-shared/Modal';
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

/** The server's question before a key replaces a license that still works. */
function replaceQuestion(err: unknown): string | null {
  const { field, message } = toApiError(err);
  return field === 'replace' ? message : null;
}

export function LicenseChange({ status }: { status: LicenseStatus }): JSX.Element {
  const { t } = useTranslation('settings');
  const { t: tc } = useTranslation('common');
  const { isAdmin } = useRole();
  const { refresh } = useLicense();
  const [key, setKey] = useState('');
  const [saving, setSaving] = useState<'trial' | 'key' | null>(null);
  const [question, setQuestion] = useState<string | null>(null);
  const action = useApiActionError([key]);

  if (!isAdmin) {
    return <p className="text-text-muted">{t('license.adminOnly')}</p>;
  }

  const save = async (what: 'trial' | 'key', replace?: true): Promise<void> => {
    setSaving(what);
    setQuestion(null);
    const result = await action.run(async () => {
      if (what === 'trial') return api.post<LicenseSavedResponse>('/api/v1/license/trial', {});
      const body: LicenseActivateRequest = {
        licenseKey: key.trim(),
        ...(replace ? { replace } : {}),
      };
      try {
        return await api.post<LicenseSavedResponse>('/api/v1/license/activate', body);
      } catch (err) {
        const asked = replaceQuestion(err);
        if (asked === null) throw err;
        setQuestion(asked);
        return null;
      }
    });
    if (result.ok && result.value) {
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
      <Modal
        open={question !== null}
        onClose={() => setQuestion(null)}
        title={t('license.replaceTitle')}
        closeLabel={tc('buttons.close')}
        size="sm"
        data-testid="license-replace-dialog"
        footer={
          <>
            <Button onClick={() => setQuestion(null)} data-autofocus="">
              {tc('buttons.cancel')}
            </Button>
            <Button
              variant="destructive"
              onClick={() => void save('key', true)}
              data-testid="license-replace"
            >
              {t('license.replace')}
            </Button>
          </>
        }
      >
        <p>{question}</p>
      </Modal>
    </div>
  );
}
