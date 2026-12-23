/**
 * VendorIntegrationFields: whether Seed may read one vendor's management API
 * and, when it may, the address and key it needs (P-D12). Shared by the
 * Settings section and the first-run question.
 */

import { Button } from '@mustardseednetworks/ui-shared/Button';
import { FormField } from '@mustardseednetworks/ui-shared/FormField';
import { Input } from '@mustardseednetworks/ui-shared/Input';
import { RadioGroup } from '@mustardseednetworks/ui-shared/RadioGroup';
import type { JSX } from 'react';
import { useTranslation } from 'react-i18next';
import type { Vendor, VendorIntegration } from '../../../hooks/useVendorIntegration';

/** Meraki has one public address; a firewall or Panorama is the operator's own. */
const ENDPOINT_EXAMPLE: Record<Vendor, string> = {
  meraki: 'https://api.meraki.com/api/v1',
  paloalto: 'https://panorama.example.com',
};

export function VendorIntegrationFields({
  vendor,
  integration: { stored, draft, setDraft },
}: {
  vendor: Vendor;
  integration: VendorIntegration;
}): JSX.Element {
  const { t } = useTranslation(['settings', 'common']);
  const id = `integration-${vendor}`;
  const keyStored = stored?.hasApiKey === true && !draft.clearApiKey;

  return (
    <fieldset disabled={stored === null} className="stack">
      <RadioGroup
        label={t(`integrations.${vendor}.choice`)}
        name={`${id}-choice`}
        orientation="horizontal"
        value={draft.choice}
        onValueChange={(choice): void =>
          setDraft((current) => ({ ...current, choice: choice === 'on' ? 'on' : 'off' }))
        }
        options={[
          { value: 'off', label: t('integrations.no'), 'data-testid': `${id}-off` },
          { value: 'on', label: t('integrations.yes'), 'data-testid': `${id}-on` },
        ]}
      />
      {draft.choice === 'on' ? (
        <div className="stack pt-2">
          <FormField
            id={`${id}-endpoint`}
            label={t(`integrations.${vendor}.endpoint`)}
            hint={t(`integrations.${vendor}.endpointHint`)}
          >
            {(control) => (
              <Input
                {...control}
                data-testid={`${id}-endpoint`}
                autoComplete="off"
                value={draft.endpoint}
                placeholder={ENDPOINT_EXAMPLE[vendor]}
                onChange={(e): void => {
                  const endpoint = e.target.value;
                  setDraft((current) => ({ ...current, endpoint }));
                }}
              />
            )}
          </FormField>
          <FormField
            id={`${id}-key`}
            label={t('integrations.apiKey')}
            hint={keyStored ? t('integrations.apiKeyStoredHint') : t('integrations.apiKeyHint')}
            {...(keyStored && stored.apiKeyNeedsReentry && draft.apiKey === ''
              ? { error: t('common:secret.needsReentry') }
              : {})}
          >
            {(control) => (
              <Input
                {...control}
                data-testid={`${id}-key`}
                type="password"
                autoComplete="off"
                value={draft.apiKey}
                placeholder={keyStored ? t('integrations.keyStored') : ''}
                onChange={(e): void => {
                  const apiKey = e.target.value;
                  setDraft((current) => ({ ...current, apiKey, clearApiKey: false }));
                }}
              />
            )}
          </FormField>
        </div>
      ) : null}
      {keyStored && draft.apiKey === '' ? (
        <div>
          <Button
            size="sm"
            data-testid={`${id}-clear-key`}
            onClick={(): void => setDraft((current) => ({ ...current, clearApiKey: true }))}
          >
            {t('integrations.clearKey')}
          </Button>
        </div>
      ) : null}
    </fieldset>
  );
}
