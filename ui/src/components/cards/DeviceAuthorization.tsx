/**
 * The operator's class for one discovered device (S6-3d): a pill beside the
 * device's name, and the control in its details panel that sets it. A viewer
 * sees the class and what it means, but no control.
 */

import { toApiError } from '@mustardseednetworks/auth-ui/errors';
import { FormField } from '@mustardseednetworks/ui-shared/FormField';
import { Select } from '@mustardseednetworks/ui-shared/Select';
import { StatusPill, type StatusTone } from '@mustardseednetworks/ui-shared/StatusPill';
import type { TFunction } from 'i18next';
import type { JSX } from 'react';
import { useTranslation } from 'react-i18next';
import { useRole } from '../../contexts/RoleContext';
import {
  classOf,
  DEVICE_CLASSES,
  type DeviceClass,
  useDeviceAuthorizations,
  useSetDeviceAuthorization,
} from '../../hooks/useDeviceAuthorizations';
import { ApiActionError } from '../ui/ApiActionError';

const TONE: Record<DeviceClass, StatusTone> = {
  unknown: 'unknown',
  authorized: 'success',
  neighbor: 'info',
  flagged: 'warning',
  unauthorized: 'error',
};

function classLabel(t: TFunction<'cards'>, deviceClass: DeviceClass): string {
  switch (deviceClass) {
    case 'unknown':
      return t('discovery.authorization.class.unknown');
    case 'authorized':
      return t('discovery.authorization.class.authorized');
    case 'neighbor':
      return t('discovery.authorization.class.neighbor');
    case 'flagged':
      return t('discovery.authorization.class.flagged');
    case 'unauthorized':
      return t('discovery.authorization.class.unauthorized');
  }
}

function classMeaning(t: TFunction<'cards'>, deviceClass: DeviceClass): string {
  switch (deviceClass) {
    case 'unknown':
      return t('discovery.authorization.meaning.unknown');
    case 'authorized':
      return t('discovery.authorization.meaning.authorized');
    case 'neighbor':
      return t('discovery.authorization.meaning.neighbor');
    case 'flagged':
      return t('discovery.authorization.meaning.flagged');
    case 'unauthorized':
      return t('discovery.authorization.meaning.unauthorized');
  }
}

/** The device's class, or nothing for a device nobody has classed. */
export function DeviceClassPill({ mac }: { mac: string }): JSX.Element | null {
  const { t } = useTranslation('cards');
  const { data } = useDeviceAuthorizations();
  const deviceClass = classOf(data, mac);
  if (deviceClass === 'unknown') {
    return null;
  }
  return (
    <span data-testid="device-class">
      <StatusPill tone={TONE[deviceClass]} label={classLabel(t, deviceClass)} />
    </span>
  );
}

export function DeviceAuthorizationControl({ mac }: { mac: string }): JSX.Element {
  const { t } = useTranslation('cards');
  const { canWrite } = useRole();
  const { data, error, refetch } = useDeviceAuthorizations();
  const set = useSetDeviceAuthorization(mac);

  if (error) {
    return (
      <ApiActionError
        error={toApiError(error)}
        onRetry={(): void => {
          void refetch();
        }}
        data-testid="device-authorization-error"
      />
    );
  }

  const stored = classOf(data, mac);
  if (!canWrite) {
    return (
      <p className="caption text-text-secondary" data-testid="device-authorization-meaning">
        {classMeaning(t, stored)}
      </p>
    );
  }
  // While a write is in flight the control shows what was asked for.
  const shown = set.isPending ? set.variables : stored;
  return (
    <div className="stack-xs max-w-sm" data-testid="device-authorization">
      <FormField label={t('discovery.authorization.label')} hint={classMeaning(t, shown)}>
        {(field) => (
          <Select
            {...field}
            value={shown}
            disabled={!data || set.isPending}
            options={DEVICE_CLASSES.map((c) => ({ value: c, label: classLabel(t, c) }))}
            onValueChange={(value): void => {
              const next = DEVICE_CLASSES.find((c) => c === value);
              if (next) {
                set.mutate(next);
              }
            }}
            data-testid="device-authorization-select"
          />
        )}
      </FormField>
      <ApiActionError
        error={set.error ? toApiError(set.error) : null}
        data-testid="device-authorization-save-error"
      />
    </div>
  );
}
