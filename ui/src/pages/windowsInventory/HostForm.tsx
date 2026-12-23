/** HostForm: add or edit a Windows host Seed collects inventory from. */

import { Button } from '@mustardseednetworks/ui-shared/Button';
import { FormField } from '@mustardseednetworks/ui-shared/FormField';
import { Input } from '@mustardseednetworks/ui-shared/Input';
import { Modal } from '@mustardseednetworks/ui-shared/Modal';
import { type FormEvent, type JSX, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { ApiActionError, useApiActionError } from '../../components/ui/ApiActionError';
import { useVaultLogin, VaultLoginFields } from '../../components/ui/VaultLogin';
import { saveWindowsHost } from '../../hooks/useWindowsInventory';
import type { WMITargetResponse } from '../../types/generated/wmi-target-response';

export function HostForm({
  host: edited,
  onSaved,
  onCancel,
}: {
  /** The host being edited; absent when adding one. */
  host?: WMITargetResponse;
  onSaved: (host: WMITargetResponse) => void;
  onCancel: () => void;
}): JSX.Element {
  const { t } = useTranslation(['pages', 'common']);
  const [name, setName] = useState(edited?.name ?? '');
  const [host, setHost] = useState(edited?.host ?? '');
  const [port, setPort] = useState(edited ? String(edited.port) : '');
  const login = useVaultLogin({ kind: 'winrm', current: edited?.credentialsId ?? '' });
  const [saving, setSaving] = useState(false);
  const action = useApiActionError([name, host, port, login.credential, login.draft]);

  const submit = async (e: FormEvent): Promise<void> => {
    e.preventDefault();
    setSaving(true);
    const result = await action.run(async () =>
      saveWindowsHost(
        {
          name: name.trim(),
          host: host.trim(),
          ...(port ? { port: Number(port) } : {}),
          credentialsId: await login.resolve(),
        },
        edited?.id,
      ),
    );
    setSaving(false);
    if (result.ok) {
      onSaved(result.value);
    }
  };

  return (
    <Modal
      open
      onClose={onCancel}
      closeLabel={t('common:buttons.close')}
      title={edited ? t('windowsInventory.form.editTitle') : t('windowsInventory.addHost')}
      size="md"
      // A stray click outside would throw away a half-typed host.
      closeOnBackdrop={false}
      footer={
        <>
          <Button onClick={onCancel}>{t('common:buttons.cancel')}</Button>
          <Button
            type="submit"
            form="windows-host-form"
            variant="primary"
            loading={saving}
            disabled={!login.credential}
            data-testid="windows-host-save"
          >
            {edited ? t('windowsInventory.form.save') : t('windowsInventory.addHost')}
          </Button>
        </>
      }
    >
      <form id="windows-host-form" className="space-y-4" onSubmit={(e): void => void submit(e)}>
        <p className="text-sm text-text-secondary">{t('windowsInventory.form.requirement')}</p>
        <ApiActionError error={action.error} />
        <FormField label={t('windowsInventory.form.name')} required>
          {(control) => (
            <Input
              {...control}
              value={name}
              onChange={(e): void => setName(e.target.value)}
              required
              data-testid="windows-host-name"
            />
          )}
        </FormField>
        <FormField
          label={t('windowsInventory.form.host')}
          hint={t('windowsInventory.form.hostHint')}
          required
        >
          {(control) => (
            <Input
              {...control}
              value={host}
              onChange={(e): void => setHost(e.target.value)}
              required
              data-testid="windows-host-address"
            />
          )}
        </FormField>
        <FormField label={t('windowsInventory.form.port')}>
          {(control) => (
            <Input
              {...control}
              type="number"
              min={1}
              max={65535}
              value={port}
              onChange={(e): void => setPort(e.target.value)}
              placeholder="5986"
              data-testid="windows-host-port"
            />
          )}
        </FormField>
        <VaultLoginFields login={login} testId="windows-host" />
      </form>
    </Modal>
  );
}
