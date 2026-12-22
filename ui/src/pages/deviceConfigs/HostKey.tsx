/** HostKey: the SSH host key a target's backups are pinned to (UI-SEED-45). */

import type { JSX } from 'react';
import { useTranslation } from 'react-i18next';
import { PinnedIdentity } from '../../components/ui/PinnedIdentity';
import {
  confirmDeviceConfigHostKey,
  forgetDeviceConfigHostKey,
} from '../../hooks/useDeviceConfigs';
import type { DeviceConfigTarget } from '../../types/deviceConfigs';

export function HostKey({
  target,
  onChanged,
}: {
  target: DeviceConfigTarget;
  onChanged: () => void;
}): JSX.Element {
  const { t } = useTranslation('pages');
  return (
    <PinnedIdentity
      testId="config-host-key"
      pinned={target.hostKeySha256}
      pending={target.pendingHostKeySha256}
      copy={{
        heading: t('deviceConfigs.hostKey.heading'),
        pinned: t('deviceConfigs.hostKey.pinned'),
        pending: t('deviceConfigs.hostKey.pending'),
        none: t('deviceConfigs.hostKey.none'),
        confirm: t('deviceConfigs.hostKey.confirm'),
        forget: t('deviceConfigs.hostKey.forget'),
        forgetTitle: t('deviceConfigs.hostKey.forgetTitle', { name: target.name }),
        forgetMessage: t('deviceConfigs.hostKey.forgetMessage'),
      }}
      onConfirm={(fingerprint) => confirmDeviceConfigHostKey(target.id, fingerprint)}
      onForget={() => forgetDeviceConfigHostKey(target.id)}
      onChanged={onChanged}
    />
  );
}
