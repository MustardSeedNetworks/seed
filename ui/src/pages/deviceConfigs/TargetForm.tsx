/**
 * TargetForm — add or edit a configuration backup target (UI-SEED-45).
 *
 * A backup signs in over SSH with a credential from the vault.
 */

import { Alert } from '@mustardseednetworks/ui-shared/Alert';
import { Button } from '@mustardseednetworks/ui-shared/Button';
import { FormField } from '@mustardseednetworks/ui-shared/FormField';
import { Input } from '@mustardseednetworks/ui-shared/Input';
import { Modal } from '@mustardseednetworks/ui-shared/Modal';
import { Select } from '@mustardseednetworks/ui-shared/Select';
import { type FormEvent, type JSX, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useVaultLogin, VaultLoginFields } from '../../components/ui/VaultLogin';
import type {
  DeviceConfigPlatform,
  DeviceConfigTarget,
  DeviceConfigTargetInput,
} from '../../types/deviceConfigs';

const PLATFORMS: readonly DeviceConfigPlatform[] = [
  'cisco-ios',
  'cisco-nxos',
  'arista-eos',
  'juniper-junos',
  'netconf',
];

export interface TargetFormProps {
  /** The target being edited; absent when adding one. */
  target?: DeviceConfigTarget;
  onSubmit: (input: DeviceConfigTargetInput) => Promise<void>;
  onCancel: () => void;
}

export function TargetForm({ target, onSubmit, onCancel }: TargetFormProps): JSX.Element {
  const { t } = useTranslation(['pages', 'common']);
  const [name, setName] = useState(target?.name ?? '');
  const [host, setHost] = useState(target?.host ?? '');
  const [port, setPort] = useState(target ? String(target.port) : '');
  const [platform, setPlatform] = useState<DeviceConfigPlatform>(target?.platform ?? 'cisco-ios');
  const login = useVaultLogin({ kind: 'ssh', current: target?.credentialsId ?? '' });
  const [submitting, setSubmitting] = useState(false);
  const [formError, setFormError] = useState<string | null>(null);

  async function handleSubmit(e: FormEvent<HTMLFormElement>): Promise<void> {
    e.preventDefault();
    if (!login.credential) {
      setFormError(t('deviceConfigs.form.credentialRequired'));
      return;
    }
    setSubmitting(true);
    setFormError(null);
    try {
      await onSubmit({
        name: name.trim(),
        host: host.trim(),
        port: port ? Number(port) : undefined,
        platform,
        credentialsId: await login.resolve(),
      });
    } catch (err) {
      setFormError(err instanceof Error ? err.message : t('deviceConfigs.form.saveFailed'));
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <Modal
      open
      onClose={onCancel}
      closeLabel={t('common:buttons.close')}
      size="md"
      footer={
        <>
          <Button onClick={onCancel}>{t('common:buttons.cancel')}</Button>
          <Button
            type="submit"
            form="device-config-target-form"
            variant="primary"
            loading={submitting}
            disabled={login.loading}
            data-testid="config-target-save"
          >
            {submitting
              ? t('common:common.saving')
              : target
                ? t('deviceConfigs.form.save')
                : t('deviceConfigs.form.add')}
          </Button>
        </>
      }
      title={target ? t('deviceConfigs.form.editTitle') : t('deviceConfigs.form.addTitle')}
      // A stray click outside would throw away a half-typed device.
      closeOnBackdrop={false}
    >
      <form
        id="device-config-target-form"
        onSubmit={(e): void => {
          void handleSubmit(e);
        }}
      >
        {formError ? (
          <div data-testid="config-target-form-error" className="mb-4">
            <Alert tone="error">{formError}</Alert>
          </div>
        ) : null}

        <div className="space-y-4">
          <FormField label={t('deviceConfigs.form.name')} required>
            {(control) => (
              <Input
                {...control}
                value={name}
                onChange={(e): void => setName(e.target.value)}
                required
                data-testid="config-target-name"
              />
            )}
          </FormField>
          <FormField label={t('deviceConfigs.form.host')} required>
            {(control) => (
              <Input
                {...control}
                value={host}
                onChange={(e): void => setHost(e.target.value)}
                required
                placeholder="10.0.0.1"
                data-testid="config-target-host"
              />
            )}
          </FormField>
          <FormField label={t('deviceConfigs.form.platform')}>
            {(control) => (
              <Select
                {...control}
                value={platform}
                onValueChange={(value): void => setPlatform(value as DeviceConfigPlatform)}
                options={PLATFORMS.map((p) => ({
                  value: p,
                  label: t(`deviceConfigs.platform.${p}`),
                }))}
                data-testid="config-target-platform"
              />
            )}
          </FormField>
          <FormField label={t('deviceConfigs.form.port')}>
            {(control) => (
              <Input
                {...control}
                type="number"
                min={1}
                max={65535}
                value={port}
                onChange={(e): void => setPort(e.target.value)}
                placeholder={platform === 'netconf' ? '830' : '22'}
                data-testid="config-target-port"
              />
            )}
          </FormField>
          <VaultLoginFields login={login} testId="config-target" />
        </div>
      </form>
    </Modal>
  );
}
