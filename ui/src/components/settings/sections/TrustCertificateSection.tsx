import { CollapsibleSection } from '@mustardseednetworks/ui-shared/CollapsibleSection';
import type React from 'react';
import { useTranslation } from 'react-i18next';
import { TrustCertificate } from '../../trust/TrustCertificate';

/** Settings > General: trust Seed's certificate on the computer browsing it. */
export function TrustCertificateSection(): React.ReactElement {
  const { t } = useTranslation('common');
  return (
    <CollapsibleSection
      title={t('trustCertificate.title')}
      id="trust-certificate-section"
      data-testid="trust-certificate-section"
    >
      <TrustCertificate />
    </CollapsibleSection>
  );
}
