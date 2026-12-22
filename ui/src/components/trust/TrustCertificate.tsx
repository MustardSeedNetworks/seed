import { toApiError } from '@mustardseednetworks/auth-ui/errors';
import {
  type CertificateFile,
  type CertificateFormat,
  TrustCertificate as SharedTrustCertificate,
} from '@mustardseednetworks/ui-shared/TrustCertificate';
import type React from 'react';
import { useTranslation } from 'react-i18next';
import { downloadCertificate } from '../../api';
import { ApiActionError } from '../ui/ApiActionError';

const FILE_NAMES: Record<CertificateFormat, string> = {
  macos: 'seed.mobileconfig',
  crt: 'seed.crt',
};

async function fetchCertificate(format: CertificateFormat): Promise<CertificateFile> {
  return {
    blob: await downloadCertificate(format),
    filename: FILE_NAMES[format],
  };
}

/**
 * Trust this certificate: ui-shared's TrustCertificate with Seed's copy, its
 * certificate endpoint and its error presentation. The file names are the
 * ones the steps refer to.
 */
export function TrustCertificate(): React.ReactElement {
  const { t } = useTranslation('common');
  return (
    <SharedTrustCertificate
      labels={{
        what: t('trustCertificate.what'),
        downloadMacos: t('trustCertificate.downloadMacos'),
        downloadCrt: t('trustCertificate.downloadCrt'),
        stepsMacos: t('trustCertificate.stepsMacos'),
        stepsWindows: t('trustCertificate.stepsWindows'),
        stepsLinux: t('trustCertificate.stepsLinux'),
      }}
      fetchCertificate={fetchCertificate}
      renderError={(error) => (
        <ApiActionError error={toApiError(error)} data-testid="trust-certificate-error" />
      )}
    />
  );
}
