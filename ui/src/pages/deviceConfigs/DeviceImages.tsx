/**
 * DeviceImages: the software images Seed holds, and the two steps that move a
 * device onto one (P-D3). Staging copies the image and sets it to boot next;
 * the device keeps running. A reload is separate because the device goes down
 * and Seed cannot bring it back from a bad image.
 */

import { Alert, type AlertProps } from '@mustardseednetworks/ui-shared/Alert';
import { Button } from '@mustardseednetworks/ui-shared/Button';
import { Card } from '@mustardseednetworks/ui-shared/Card';
import { ConfirmDialog } from '@mustardseednetworks/ui-shared/ConfirmDialog';
import { DataTable, type DataTableColumn } from '@mustardseednetworks/ui-shared/DataTable';
import { EmptyState } from '@mustardseednetworks/ui-shared/EmptyState';
import { FormField } from '@mustardseednetworks/ui-shared/FormField';
import { Modal } from '@mustardseednetworks/ui-shared/Modal';
import { Select } from '@mustardseednetworks/ui-shared/Select';
import { useLocale } from '@mustardseednetworks/ui-shared/useLocale';
import { useTableLabels } from '@mustardseednetworks/ui-shared/useTableLabels';
import { type JSX, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { ApiActionError, useApiActionError } from '../../components/ui/ApiActionError';
import { useRole } from '../../contexts/RoleContext';
import {
  deleteDeviceImage,
  isReloadResult,
  isStageResult,
  reloadOntoImage,
  stageDeviceImage,
  useDeviceImages,
} from '../../hooks/useDeviceImages';
import { type JobRunState, useJobRun } from '../../hooks/useJobRun';
import { formatBytes } from '../../lib/format';
import type { DeviceConfigTarget } from '../../types/deviceConfigs';
import type { DeviceImage, ImageReloadResult, ImageStageResult } from '../../types/deviceImages';
import { ImageUploadForm } from './ImageUploadForm';

type Step = 'stage' | 'reload';

type Open =
  | { kind: 'upload' }
  | { kind: 'delete'; image: DeviceImage }
  | { kind: Step; image: DeviceImage };

export function DeviceImages({ targets }: { targets: DeviceConfigTarget[] }): JSX.Element {
  const { t } = useTranslation(['pages', 'common']);
  const { isAdmin } = useRole();
  const images = useDeviceImages();
  const [open, setOpen] = useState<Open | null>(null);
  /** The device the last staging or reload was for. */
  const [device, setDevice] = useState('');
  const action = useApiActionError([]);
  const stoppedHint = t('deviceConfigs.stoppedHint');
  const staging = useJobRun(isStageResult, () => undefined, stoppedHint);
  const reloading = useJobRun(isReloadResult, () => undefined, stoppedHint);
  const busy = staging.run.kind === 'running' || reloading.run.kind === 'running';

  const close = (): void => setOpen(null);

  const remove = async (image: DeviceImage): Promise<void> => {
    close();
    const result = await action.run(() => deleteDeviceImage(image.id));
    if (result.ok) {
      void images.refetch();
    }
  };

  const begin = (step: Step, image: DeviceImage, target: DeviceConfigTarget): void => {
    close();
    setDevice(target.name);
    if (step === 'stage') {
      void staging.start(() => stageDeviceImage(image.id, target.id));
    } else {
      void reloading.start(() => reloadOntoImage(image.id, target.id));
    }
  };

  return (
    <Card title={t('deviceConfigs.images.title')}>
      <div data-testid="device-images" className="space-y-3">
        <p className="text-sm text-text-secondary">
          {isAdmin ? t('deviceConfigs.images.intro') : t('deviceConfigs.images.introOperator')}
        </p>
        {isAdmin ? (
          <Button
            data-testid="device-image-upload"
            size="sm"
            onClick={(): void => setOpen({ kind: 'upload' })}
          >
            {t('deviceConfigs.images.upload')}
          </Button>
        ) : null}
        <ApiActionError error={action.error} />
        <StageStatus run={staging.run} device={device} />
        <ReloadStatus run={reloading.run} device={device} />
        {images.error ? (
          <Alert tone="error">
            {t('deviceConfigs.images.loadFailed', { reason: images.error.message })}
          </Alert>
        ) : (
          <ImageTable
            images={images.data?.images ?? null}
            {...(isAdmin ? { onOpen: setOpen, busy } : {})}
          />
        )}
      </div>

      {open?.kind === 'upload' ? (
        <ImageUploadForm
          onClose={close}
          onUploaded={(): void => {
            close();
            void images.refetch();
          }}
        />
      ) : null}
      {open?.kind === 'stage' || open?.kind === 'reload' ? (
        <ImageStepForm
          step={open.kind}
          image={open.image}
          targets={targets}
          onClose={close}
          onSubmit={(target): void => begin(open.kind, open.image, target)}
        />
      ) : null}
      <ConfirmDialog
        open={open?.kind === 'delete'}
        title={t('deviceConfigs.images.deleteTitle', {
          name: open?.kind === 'delete' ? open.image.name : '',
        })}
        message={t('deviceConfigs.images.deleteMessage')}
        confirmLabel={t('common:buttons.delete')}
        cancelLabel={t('common:buttons.cancel')}
        closeLabel={t('common:buttons.close')}
        onConfirm={(): void => {
          if (open?.kind === 'delete') {
            void remove(open.image);
          }
        }}
        onCancel={close}
      />
    </Card>
  );
}

function ImageTable({
  images,
  onOpen,
  busy = false,
}: {
  images: DeviceImage[] | null;
  /** Absent for an operator, who only reads the list. */
  onOpen?: (open: Open) => void;
  busy?: boolean;
}): JSX.Element {
  const { t } = useTranslation(['pages', 'common']);
  const locale = useLocale();
  const labels = useTableLabels<DeviceImage>({ loading: t('common:status.loading') });
  const columns: DataTableColumn<DeviceImage>[] = [
    {
      key: 'name',
      header: t('deviceConfigs.images.labelName'),
      cell: (image) => (
        <span data-testid={`device-image-${image.id}`} className="figure text-text-primary">
          {image.name}
        </span>
      ),
      sortValue: (image) => image.name,
    },
    {
      key: 'platform',
      header: t('deviceConfigs.images.labelPlatform'),
      cell: (image) => t(`deviceConfigs.platform.${image.platform}`),
    },
    {
      key: 'size',
      header: t('deviceConfigs.images.columnSize'),
      align: 'right',
      cell: (image) => formatBytes(image.size),
      sortValue: (image) => image.size,
    },
    {
      key: 'uploadedAt',
      header: t('deviceConfigs.images.columnUploaded'),
      cell: (image) =>
        t('deviceConfigs.images.uploadedBy', {
          when: new Date(image.uploadedAt).toLocaleString(locale),
          user: image.uploadedBy,
        }),
      sortValue: (image) => image.uploadedAt,
    },
  ];
  return (
    <DataTable
      rows={images ?? []}
      columns={columns}
      getRowKey={(image) => image.id}
      caption={t('deviceConfigs.images.title')}
      labels={labels}
      loading={images === null}
      pageSize={10}
      empty={<EmptyState title={t('deviceConfigs.images.none')} />}
      {...(onOpen
        ? {
            rowActions: (image: DeviceImage) => (
              <div className="flex gap-2">
                <Button
                  size="xs"
                  disabled={busy}
                  data-testid={`device-image-stage-${image.id}`}
                  onClick={(): void => onOpen({ kind: 'stage', image })}
                >
                  {t('deviceConfigs.images.stage')}
                </Button>
                <Button
                  size="xs"
                  disabled={busy}
                  data-testid={`device-image-reload-${image.id}`}
                  onClick={(): void => onOpen({ kind: 'reload', image })}
                >
                  {t('deviceConfigs.images.reload')}
                </Button>
                <Button
                  size="xs"
                  variant="destructive"
                  disabled={busy}
                  data-testid={`device-image-delete-${image.id}`}
                  onClick={(): void => onOpen({ kind: 'delete', image })}
                >
                  {t('common:buttons.delete')}
                </Button>
              </div>
            ),
          }
        : {})}
    />
  );
}

/** Picks the device and says what the step does to it. */
function ImageStepForm({
  step,
  image,
  targets,
  onClose,
  onSubmit,
}: {
  step: Step;
  image: DeviceImage;
  targets: DeviceConfigTarget[];
  onClose: () => void;
  onSubmit: (target: DeviceConfigTarget) => void;
}): JSX.Element {
  const { t } = useTranslation(['pages', 'common']);
  const [targetId, setTargetId] = useState('');
  // The daemon signs in with the push login, over a trusted host key.
  const usable = targets.filter(
    (candidate) =>
      candidate.platform === image.platform &&
      candidate.pushCredentialsId &&
      candidate.hostKeySha256,
  );
  const target = usable.find((candidate) => candidate.id === targetId);
  const isReload = step === 'reload';
  return (
    <Modal
      open
      onClose={onClose}
      closeLabel={t('common:buttons.close')}
      title={
        isReload
          ? t('deviceConfigs.images.reloadTitle', { name: image.name })
          : t('deviceConfigs.images.stageTitle', { name: image.name })
      }
      size="md"
      footer={
        <>
          <Button onClick={onClose}>{t('common:buttons.cancel')}</Button>
          <Button
            variant={isReload ? 'destructive' : 'primary'}
            disabled={!target}
            data-testid="device-image-step-submit"
            onClick={(): void => {
              if (target) {
                onSubmit(target);
              }
            }}
          >
            {isReload ? t('deviceConfigs.images.reload') : t('deviceConfigs.images.stage')}
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        {isReload ? (
          <Alert tone="warning">{t('deviceConfigs.images.reloadWarning')}</Alert>
        ) : (
          <p className="text-sm text-text-secondary">{t('deviceConfigs.images.stageHint')}</p>
        )}
        {usable.length === 0 ? (
          <p data-testid="device-image-no-target" className="text-sm text-text-secondary">
            {t('deviceConfigs.images.noTarget', {
              platform: t(`deviceConfigs.platform.${image.platform}`),
            })}
          </p>
        ) : (
          <FormField label={t('deviceConfigs.images.labelDevice')} required>
            {(control) => (
              <Select
                {...control}
                value={targetId}
                onValueChange={setTargetId}
                placeholder={t('deviceConfigs.images.pickDevice')}
                options={usable.map((candidate) => ({
                  value: candidate.id,
                  label: `${candidate.name} (${candidate.host})`,
                }))}
                data-testid="device-image-target"
              />
            )}
          </FormField>
        )}
      </div>
    </Modal>
  );
}

type Tone = NonNullable<AlertProps['tone']>;

const STAGE_TONE: Record<ImageStageResult['outcome'], Tone> = {
  boot_set: 'success',
  refused: 'warning',
  failed: 'error',
};

const RELOAD_TONE: Record<ImageReloadResult['outcome'], Tone> = {
  verified: 'success',
  refused: 'warning',
  failed: 'error',
  wrong_image: 'error',
  unreachable: 'error',
};

function StageStatus({
  run,
  device,
}: {
  run: JobRunState<ImageStageResult>;
  device: string;
}): JSX.Element | null {
  const { t } = useTranslation(['pages']);
  if (run.kind === 'failed') {
    return <ApiActionError error={run.error} />;
  }
  if (run.kind === 'idle') {
    return null;
  }
  return (
    <div data-testid="device-image-stage-status">
      {run.kind === 'running' ? (
        <Alert tone="info">{t('deviceConfigs.images.staging', { device })}</Alert>
      ) : (
        <Alert tone={STAGE_TONE[run.result.outcome]}>
          {t(`deviceConfigs.images.stageOutcome.${run.result.outcome}`, { device })}
          <Reason reason={run.result.reason} />
        </Alert>
      )}
    </div>
  );
}

function ReloadStatus({
  run,
  device,
}: {
  run: JobRunState<ImageReloadResult>;
  device: string;
}): JSX.Element | null {
  const { t } = useTranslation(['pages']);
  if (run.kind === 'failed') {
    return <ApiActionError error={run.error} />;
  }
  if (run.kind === 'idle') {
    return null;
  }
  return (
    <div data-testid="device-image-reload-status">
      {run.kind === 'running' ? (
        <Alert tone="info">{t('deviceConfigs.images.reloading', { device })}</Alert>
      ) : (
        <Alert tone={RELOAD_TONE[run.result.outcome]}>
          {t(`deviceConfigs.images.reloadOutcome.${run.result.outcome}`, {
            device,
            version: run.result.version ?? '',
          })}
          <Reason reason={run.result.reason} />
        </Alert>
      )}
    </div>
  );
}

function Reason({ reason }: { reason: string | undefined }): string | null {
  const { t } = useTranslation(['pages']);
  return reason ? ` ${t('deviceConfigs.push.reason', { reason })}` : null;
}
