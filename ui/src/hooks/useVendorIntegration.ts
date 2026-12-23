/**
 * useVendorIntegration loads and saves one opt-in vendor management API
 * (P-D12): Cisco Meraki's Dashboard API or the PAN-OS XML API. The API key is
 * write-only: the server reports whether one is stored, and an empty key on
 * save keeps it.
 */

import type { IntegrationSettingsResponse } from '../types/generated/integration-settings-response';
import type { IntegrationSettingsUpdate } from '../types/generated/integration-settings-update';
import { type OptInSettings, useOptInSettings } from './useOptInSettings';

export type Vendor = 'meraki' | 'paloalto';

export interface IntegrationDraft {
  choice: IntegrationSettingsUpdate['choice'];
  endpoint: string;
  /** Newly entered key; empty means keep the stored one. */
  apiKey: string;
  clearApiKey: boolean;
}

export type VendorIntegration = OptInSettings<IntegrationSettingsResponse, IntegrationDraft>;

function draftOf(stored: IntegrationSettingsResponse | null): IntegrationDraft {
  return {
    choice: stored?.choice === 'on' ? 'on' : 'off',
    endpoint: stored?.endpoint ?? '',
    apiKey: '',
    clearApiKey: false,
  };
}

function updateOf(draft: IntegrationDraft): IntegrationSettingsUpdate {
  const apiKey = draft.apiKey.trim();
  return {
    choice: draft.choice,
    endpoint: draft.endpoint.trim(),
    ...(apiKey === '' ? {} : { apiKey }),
    ...(apiKey === '' && draft.clearApiKey ? { clearApiKey: true } : {}),
  };
}

export function useVendorIntegration(vendor: Vendor): VendorIntegration {
  return useOptInSettings(`/api/v1/integrations/${vendor}`, draftOf, updateOf);
}
