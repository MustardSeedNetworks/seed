/**
 * SetupIntegrationsStep: the first-run question about reading device state
 * from Cisco Meraki and Palo Alto (P-D12, seed#3519). "No" is the default
 * answer (owner 2026-10-14). Skipping saves nothing: both stay off and
 * Settings shows them as not decided. A vendor already answered is not asked,
 * and one that cannot be read never stalls setup.
 */

import { Button } from '@mustardseednetworks/ui-shared/Button';
import { type JSX, useEffect } from 'react';
import { useTranslation } from 'react-i18next';
import {
  useVendorIntegration,
  type Vendor,
  type VendorIntegration,
} from '../../hooks/useVendorIntegration';
import { LogComponents, logger } from '../../lib/logger';
import { VendorIntegrationFields } from '../settings/sections/VendorIntegrationFields';
import { ApiActionError } from '../ui/ApiActionError';

/** Nothing left to ask: answered, or unreadable and left to Settings. */
function settled({ stored, error }: VendorIntegration): boolean {
  return stored === null ? error !== '' : stored.choice !== 'unanswered';
}

export function SetupIntegrationsStep({ onDone }: { onDone: () => void }): JSX.Element {
  const { t } = useTranslation('setup');
  const { t: tSettings } = useTranslation('settings');
  const integrations: Record<Vendor, VendorIntegration> = {
    meraki: useVendorIntegration('meraki'),
    paloalto: useVendorIntegration('paloalto'),
  };
  const asked = (['meraki', 'paloalto'] as const).filter((v) => !settled(integrations[v]));
  const loading = asked.some((vendor) => integrations[vendor].stored === null);
  const saving = asked.some((vendor) => integrations[vendor].status === 'saving');
  const done = asked.length === 0;

  useEffect((): void => {
    if (done) {
      onDone();
    }
  }, [done, onDone]);

  // Each saved answer drops its question; a refused one stays, with its reason.
  const save = async (): Promise<void> => {
    for (const vendor of asked) {
      if (await integrations[vendor].save()) {
        logger.info(LogComponents.SETUP, 'First-run integration answered', { vendor });
      }
    }
  };

  return (
    <div data-testid="setup-integrations-step" className="stack">
      <p className="body-small text-text-secondary">{tSettings('integrations.description')}</p>
      {asked.map((vendor) => (
        <div key={vendor} className="stack">
          <VendorIntegrationFields vendor={vendor} integration={integrations[vendor]} />
          <ApiActionError
            error={integrations[vendor].failure}
            data-testid={`setup-integration-${vendor}-error`}
          />
        </div>
      ))}
      <div className="flex flex-wrap gap-3">
        <Button
          variant="primary"
          data-testid="setup-integrations-save"
          disabled={loading}
          loading={saving}
          onClick={(): void => void save()}
        >
          {t('integrations.save')}
        </Button>
        <Button data-testid="setup-integrations-skip" onClick={onDone}>
          {t('integrations.skip')}
        </Button>
      </div>
      <p className="caption text-text-muted">{t('integrations.later')}</p>
    </div>
  );
}
