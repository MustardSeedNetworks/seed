import { Button } from '@mustardseednetworks/ui-shared/Button';
import type React from 'react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { type CertificateFormat, downloadCertificate } from '../../api';
import { ApiActionError, useApiActionError } from '../ui/ApiActionError';

const FILE_NAMES: Record<CertificateFormat, string> = {
  macos: 'seed.mobileconfig',
  crt: 'seed.crt',
};

/**
 * Trust this certificate: downloads Seed's certificate for the computer the
 * browser runs on, which installs it with the person approving there. Nothing
 * runs on the Seed host, so it works from any browser and needs no sudo.
 */
export function TrustCertificate(): React.ReactElement {
  const { t } = useTranslation('common');
  const [busy, setBusy] = useState<CertificateFormat | null>(null);
  const action = useApiActionError([]);
  // The certificate goes on the computer the browser runs on; lead with its form.
  const onMac = /Macintosh|Mac OS X/.test(navigator.userAgent);

  const download = async (format: CertificateFormat): Promise<void> => {
    setBusy(format);
    await action.run(async () => {
      const url = URL.createObjectURL(await downloadCertificate(format));
      const link = document.createElement('a');
      link.href = url;
      link.download = FILE_NAMES[format];
      document.body.appendChild(link);
      link.click();
      document.body.removeChild(link);
      URL.revokeObjectURL(url);
    });
    setBusy(null);
  };

  return (
    <div className="stack-sm" data-testid="trust-certificate">
      <p className="text-xs text-text-muted">{t('trustCertificate.what')}</p>
      <div className="flex flex-wrap gap-2">
        <Button
          variant={onMac ? 'primary' : 'secondary'}
          size="sm"
          loading={busy === 'macos'}
          disabled={busy !== null}
          onClick={() => void download('macos')}
          data-testid="trust-certificate-macos"
        >
          {t('trustCertificate.downloadMacos')}
        </Button>
        <Button
          variant={onMac ? 'secondary' : 'primary'}
          size="sm"
          loading={busy === 'crt'}
          disabled={busy !== null}
          onClick={() => void download('crt')}
          data-testid="trust-certificate-crt"
        >
          {t('trustCertificate.downloadCrt')}
        </Button>
      </div>
      <ul className="list-disc space-y-0.5 pl-5 text-xs text-text-muted">
        <li>{t('trustCertificate.stepsMacos')}</li>
        <li>{t('trustCertificate.stepsWindows')}</li>
        <li>{t('trustCertificate.stepsLinux')}</li>
      </ul>
      <ApiActionError error={action.error} data-testid="trust-certificate-error" />
    </div>
  );
}
