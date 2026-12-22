/**
 * PushLoginForm: turn configuration push on by choosing the login it uses. It
 * is never the backup login, which stays read-only on the device.
 */

import { Button } from '@mustardseednetworks/ui-shared/Button';
import { Modal } from '@mustardseednetworks/ui-shared/Modal';
import { type FormEvent, type JSX, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { ApiActionError, useApiActionError } from '../../components/ui/ApiActionError';
import { useVaultLogin, VaultLoginFields } from '../../components/ui/VaultLogin';
import { enableConfigPush } from '../../hooks/useConfigPush';
import type { DeviceConfigTarget } from '../../types/deviceConfigs';

export function PushLoginForm({
  target,
  onClose,
  onSaved,
}: {
  target: DeviceConfigTarget;
  onClose: () => void;
  onSaved: () => void;
}): JSX.Element {
  const { t } = useTranslation(['pages', 'common']);
  const login = useVaultLogin({ kind: 'ssh', exclude: target.credentialsId });
  const action = useApiActionError([login.credential, login.draft]);
  const [saving, setSaving] = useState(false);

  const submit = async (e: FormEvent): Promise<void> => {
    e.preventDefault();
    setSaving(true);
    const result = await action.run(async () => enableConfigPush(target.id, await login.resolve()));
    setSaving(false);
    if (result.ok) {
      onSaved();
    }
  };

  return (
    <Modal
      open
      onClose={onClose}
      closeLabel={t('common:buttons.close')}
      title={t('deviceConfigs.push.onTitle', { name: target.name })}
      size="md"
      closeOnBackdrop={false}
      footer={
        <>
          <Button onClick={onClose}>{t('common:buttons.cancel')}</Button>
          <Button
            type="submit"
            form="config-push-login-form"
            variant="primary"
            loading={saving}
            disabled={!login.credential}
            data-testid="config-push-login-save"
          >
            {t('deviceConfigs.push.turnOn')}
          </Button>
        </>
      }
    >
      <form
        id="config-push-login-form"
        className="space-y-4"
        onSubmit={(e): void => void submit(e)}
      >
        <p className="text-sm text-text-secondary">{t('deviceConfigs.push.loginHint')}</p>
        <ApiActionError error={action.error} />
        <VaultLoginFields login={login} testId="config-push" />
      </form>
    </Modal>
  );
}
