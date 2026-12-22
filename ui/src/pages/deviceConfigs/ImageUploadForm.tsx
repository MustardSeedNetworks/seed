/**
 * ImageUploadForm: send a device software image to Seed. The daemon keeps it
 * only if its bytes match the hash the vendor publishes.
 */

import { Button } from '@mustardseednetworks/ui-shared/Button';
import { FormField } from '@mustardseednetworks/ui-shared/FormField';
import { Input } from '@mustardseednetworks/ui-shared/Input';
import { Modal } from '@mustardseednetworks/ui-shared/Modal';
import { Select } from '@mustardseednetworks/ui-shared/Select';
import { type FormEvent, type JSX, useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { ApiActionError, useApiActionError } from '../../components/ui/ApiActionError';
import { uploadDeviceImage } from '../../hooks/useDeviceImages';
import type { ImagePlatform } from '../../types/deviceImages';

const PLATFORMS: ImagePlatform[] = ['cisco-ios', 'arista-eos', 'juniper-junos'];

export function ImageUploadForm({
  onClose,
  onUploaded,
}: {
  onClose: () => void;
  onUploaded: () => void;
}): JSX.Element {
  const { t } = useTranslation(['pages', 'common']);
  const [file, setFile] = useState<File | null>(null);
  const [name, setName] = useState('');
  const [platform, setPlatform] = useState<ImagePlatform>('cisco-ios');
  const [hash, setHash] = useState('');
  /** The fraction sent, or null when nothing is being sent. */
  const [sent, setSent] = useState<number | null>(null);
  const action = useApiActionError([file, name, platform, hash]);
  const uploading = useRef<AbortController | null>(null);

  // Leaving stops an upload that can run for an hour.
  useEffect(() => () => uploading.current?.abort(), []);

  const submit = async (e: FormEvent): Promise<void> => {
    e.preventDefault();
    if (!file) {
      return;
    }
    const controller = new AbortController();
    uploading.current = controller;
    setSent(0);
    const result = await action.run(() =>
      uploadDeviceImage(
        { name: name.trim(), platform, hash: hash.trim() },
        { file, onProgress: setSent, signal: controller.signal },
      ),
    );
    setSent(null);
    if (result.ok) {
      onUploaded();
    }
  };

  const percent = sent === null ? null : Math.floor(sent * 100);
  return (
    <Modal
      open
      onClose={onClose}
      closeLabel={t('common:buttons.close')}
      title={t('deviceConfigs.images.uploadTitle')}
      size="md"
      closeOnBackdrop={false}
      footer={
        <>
          <Button onClick={onClose}>
            {percent === null ? t('common:buttons.cancel') : t('deviceConfigs.images.stopUpload')}
          </Button>
          <Button
            type="submit"
            form="device-image-form"
            variant="primary"
            loading={percent !== null}
            disabled={!file || !name.trim() || !hash.trim()}
            data-testid="device-image-submit"
          >
            {t('deviceConfigs.images.upload')}
          </Button>
        </>
      }
    >
      <form id="device-image-form" className="space-y-4" onSubmit={(e): void => void submit(e)}>
        <ApiActionError error={action.error} />
        <fieldset disabled={percent !== null} className="space-y-4">
          <legend className="sr-only">{t('deviceConfigs.images.uploadTitle')}</legend>
          <FormField label={t('deviceConfigs.images.labelFile')} required>
            {(control) => (
              <input
                {...control}
                type="file"
                className="block w-full text-sm text-text-primary"
                onChange={(e): void => {
                  const picked = e.target.files?.[0] ?? null;
                  setFile(picked);
                  setName(picked?.name ?? '');
                }}
                data-testid="device-image-file"
              />
            )}
          </FormField>
          <FormField
            label={t('deviceConfigs.images.labelName')}
            hint={t('deviceConfigs.images.nameHint')}
            required
          >
            {(control) => (
              <Input
                {...control}
                value={name}
                onChange={(e): void => setName(e.target.value)}
                data-testid="device-image-name"
              />
            )}
          </FormField>
          <FormField label={t('deviceConfigs.images.labelPlatform')} required>
            {(control) => (
              <Select
                {...control}
                value={platform}
                onValueChange={(value): void => setPlatform(value as ImagePlatform)}
                options={PLATFORMS.map((value) => ({
                  value,
                  label: t(`deviceConfigs.platform.${value}`),
                }))}
                data-testid="device-image-platform"
              />
            )}
          </FormField>
          <FormField
            label={t('deviceConfigs.images.labelHash')}
            hint={t('deviceConfigs.images.hashHint')}
            required
          >
            {(control) => (
              <Input
                {...control}
                value={hash}
                onChange={(e): void => setHash(e.target.value)}
                autoComplete="off"
                spellCheck={false}
                data-testid="device-image-hash"
              />
            )}
          </FormField>
        </fieldset>
        {percent === null ? null : (
          <div className="space-y-1">
            <progress
              className="w-full"
              max={100}
              value={percent}
              aria-label={t('deviceConfigs.images.progressLabel')}
              data-testid="device-image-progress"
            />
            <p className="text-sm text-text-secondary">
              {percent === 100
                ? t('deviceConfigs.images.checking')
                : t('deviceConfigs.images.progress', { percent })}
            </p>
          </div>
        )}
      </form>
    </Modal>
  );
}
