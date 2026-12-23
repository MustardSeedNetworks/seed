/**
 * VendorIntegrationSettings: the admin's answer to reading device state from
 * Cisco Meraki and Palo Alto (P-D12, seed#3519). Both are off until an admin
 * turns them on, so an air-gapped install never calls out. The drawer mounts
 * it admin-only, as the API is.
 */

import { Button } from '@mustardseednetworks/ui-shared/Button';
import { CollapsibleSection } from '@mustardseednetworks/ui-shared/CollapsibleSection';
import { useLocale } from '@mustardseednetworks/ui-shared/useLocale';
import type { JSX } from 'react';
import { useTranslation } from 'react-i18next';
import { useVendorIntegration, type Vendor } from '../../../hooks/useVendorIntegration';
import { icon as iconTokens, layout } from '../../../styles/theme';
import { ApiActionError } from '../../ui/ApiActionError';
import { Server } from '../../ui/Icons';
import { AutoSaveIndicator } from './AutoSaveIndicator';
import { VendorIntegrationFields } from './VendorIntegrationFields';

export function VendorIntegrationSettings(): JSX.Element {
  const { t } = useTranslation('settings');
  return (
    <CollapsibleSection
      title={
        <div className={layout.inline.default}>
          <Server className={iconTokens.size.sm} />
          <span>{t('sections.integrations')}</span>
        </div>
      }
      defaultOpen={false}
      data-testid="integrations-section"
    >
      <div className="stack">
        <p className="body-small text-text-muted">{t('integrations.description')}</p>
        <VendorForm vendor="meraki" />
        <VendorForm vendor="paloalto" />
      </div>
    </CollapsibleSection>
  );
}

function VendorForm({ vendor }: { vendor: Vendor }): JSX.Element {
  const { t } = useTranslation('settings');
  const locale = useLocale();
  const integration = useVendorIntegration(vendor);
  const { stored, status, error, failure, save } = integration;
  const id = `integration-${vendor}`;
  return (
    <section
      data-testid={id}
      aria-labelledby={`${id}-heading`}
      className="stack border-t border-surface-border pt-4"
    >
      <div className={layout.inline.default}>
        <h4 id={`${id}-heading`} className="heading-4">
          {t(`integrations.${vendor}.name`)}
        </h4>
        <AutoSaveIndicator status={status === 'error' ? 'idle' : status} />
      </div>
      {stored?.choice === 'unanswered' ? (
        <p data-testid={`${id}-unanswered`} className="body-small text-status-info">
          {t('integrations.unanswered')}
        </p>
      ) : null}
      <VendorIntegrationFields vendor={vendor} integration={integration} />
      {stored?.lastSuccess ? (
        <p data-testid={`${id}-last-success`} className="caption text-text-muted">
          {t('integrations.lastSuccess', {
            time: new Date(stored.lastSuccess).toLocaleString(locale),
          })}
        </p>
      ) : null}
      {stored?.lastError && stored.lastAttempt ? (
        <p data-testid={`${id}-last-error`} className="caption text-status-error">
          {t('integrations.lastError', {
            time: new Date(stored.lastAttempt).toLocaleString(locale),
            reason: stored.lastError,
          })}
        </p>
      ) : null}
      {error !== '' && stored === null ? (
        <p role="alert" className="body-small text-status-error">
          {t('integrations.loadFailed', { reason: error })}
        </p>
      ) : null}
      <ApiActionError error={failure} data-testid={`${id}-error`} />
      <div>
        <Button
          variant="primary"
          size="sm"
          data-testid={`${id}-save`}
          disabled={stored === null}
          loading={status === 'saving'}
          onClick={(): void => void save()}
        >
          {t('integrations.save')}
        </Button>
      </div>
    </section>
  );
}
