/** HostCertificate: the WinRM listener certificate a host's collections are pinned to. */

import type { JSX } from 'react';
import { useTranslation } from 'react-i18next';
import { PinnedIdentity } from '../../components/ui/PinnedIdentity';
import { useRole } from '../../contexts/RoleContext';
import { confirmHostCertificate, forgetHostCertificate } from '../../hooks/useWindowsInventory';
import type { WMITargetResponse } from '../../types/generated/wmi-target-response';

export function HostCertificate({
  target,
  onChanged,
}: {
  target: WMITargetResponse;
  onChanged: () => void;
}): JSX.Element {
  const { t } = useTranslation('pages');
  const { canWrite } = useRole();
  return (
    <PinnedIdentity
      testId="windows-cert"
      pinned={target.certSha256}
      pending={target.pendingCertSha256}
      copy={{
        heading: t('windowsInventory.certificate.heading'),
        pinned: t('windowsInventory.certificate.pinned'),
        pending: t('windowsInventory.certificate.pending'),
        none: t('windowsInventory.certificate.none'),
        confirm: t('windowsInventory.certificate.confirm'),
        forget: t('windowsInventory.certificate.forget'),
        forgetTitle: t('windowsInventory.certificate.forgetTitle', { name: target.name }),
        forgetMessage: t('windowsInventory.certificate.forgetMessage'),
      }}
      {...(canWrite
        ? {
            onConfirm: (fingerprint: string) => confirmHostCertificate(target.id, fingerprint),
            onForget: () => forgetHostCertificate(target.id),
          }
        : {})}
      onChanged={onChanged}
    />
  );
}
