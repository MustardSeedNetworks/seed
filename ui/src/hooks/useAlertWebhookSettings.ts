/**
 * useAlertWebhookSettings
 *
 * Loads and saves the outbound alert receiver (#2605) through the main
 * settings endpoint. Unlike the other settings hooks this one does not
 * auto-save: half a signing key is not a signing key, and a debounced write of
 * one would re-point the live receiver at a secret the operator is still
 * typing. The section saves on an explicit action.
 *
 * The secret is write-only by design. The server reports whether one is stored,
 * never the material, so the input starts empty on every load and an empty
 * input on save means "leave the stored secret alone".
 */

import type { ActionErrorValue } from '@mustardseednetworks/ui-shared/ActionError';
import { useEffect, useState } from 'react';
import { api } from '../api';
import { useApiActionError } from '../components/ui/ApiActionError';
import { LogComponents, logger } from '../lib/logger';
import type { SettingsResponse } from '../types/generated/settings-response';
import type { SaveStatus } from '../types/settings';

/**
 * The outbound alert receiver (#2605).
 *
 * `secret` is write-only: the server never serves the signing material back,
 * so this field holds only what the operator has just typed and is empty on
 * load. `secretSet` is how the UI knows one is stored without seeing it.
 *
 * It lives here rather than in types/settings.ts because it is this hook's own
 * shape — nothing outside the hook and its section reads it.
 */
export interface AlertWebhookSettings {
  /** Absolute http/https receiver URL. Empty turns delivery off. */
  url: string;
  /** Newly entered signing material; empty means leave the stored one alone. */
  secret: string;
  /** Whether signing material is already stored. */
  secretSet: boolean;
  /** The stored secret cannot be decrypted, so nothing is delivered. */
  secretNeedsReentry: boolean;
  /** The address the stored secret was entered for. */
  secretUrl: string;
}

interface UseAlertWebhookSettingsResult {
  webhook: AlertWebhookSettings;
  setWebhook: React.Dispatch<React.SetStateAction<AlertWebhookSettings>>;
  status: SaveStatus;
  /** The receiver's own reason when a save was refused, for display. */
  error: ActionErrorValue | null;
  saveWebhook: () => Promise<void>;
}

export const EMPTY_ALERT_WEBHOOK: AlertWebhookSettings = {
  url: '',
  secret: '',
  secretSet: false,
  secretNeedsReentry: false,
  secretUrl: '',
};

export function useAlertWebhookSettings(): UseAlertWebhookSettingsResult {
  const [webhook, setWebhook] = useState<AlertWebhookSettings>(EMPTY_ALERT_WEBHOOK);
  const [status, setStatus] = useState<SaveStatus>('idle');
  const action = useApiActionError([webhook]);

  const fetchWebhook = async (): Promise<void> => {
    await api
      .get<SettingsResponse>('/api/v1/settings')
      .then((data) => {
        setWebhook({
          url: data.alerts.webhook.url,
          secret: '',
          secretSet: data.alerts.webhook.secretSet,
          secretNeedsReentry: data.alerts.webhook.secretNeedsReentry,
          secretUrl: data.alerts.webhook.url,
        });
      })
      .catch((err: unknown) => {
        logger.error(LogComponents.CONFIG, 'Failed to fetch alert webhook settings', err);
      });
  };

  const saveWebhook = async (): Promise<void> => {
    setStatus('saving');
    // An untouched secret input is omitted, not sent empty: the server reads an
    // empty string as "no change", and sending one on every save would be the
    // same thing said less clearly.
    const payload: { url: string; secret?: string } = { url: webhook.url };
    if (webhook.secret !== '') {
      payload.secret = webhook.secret;
    }
    const result = await action.run(() =>
      api.put('/api/v1/settings', { alerts: { webhook: payload } }),
    );
    if (!result.ok) {
      setStatus('idle');
      return;
    }
    setStatus('saved');
    // The secret has left the browser; drop it rather than keep it in state
    // where a later save would resend it.
    setWebhook((current) => ({
      url: current.url,
      secret: '',
      secretSet: current.url !== '' && (current.secret !== '' || current.secretSet),
      secretNeedsReentry: current.url !== '' && current.secret === '' && current.secretNeedsReentry,
      secretUrl: current.url,
    }));
    setTimeout(() => setStatus('idle'), 2000);
  };

  // The section loads its own state on mount rather than joining the drawer's
  // open-time orchestration: it is the only section that does not auto-save,
  // so it has nothing to synchronise with the others.
  useEffect((): void => {
    fetchWebhook().catch((err: unknown) => {
      logger.error(LogComponents.CONFIG, 'Unexpected alert settings failure', err);
    });
  }, [fetchWebhook]);

  return { webhook, setWebhook, status, error: action.error, saveWebhook };
}
