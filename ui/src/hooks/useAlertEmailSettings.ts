/**
 * useAlertEmailSettings
 *
 * Loads and saves the mail relay alerts are emailed through (P-B1, #3209)
 * through the main settings endpoint. Like the webhook it saves on an explicit
 * action: a relay is only usable once host, sender and recipients agree, and
 * the server refuses one that could never deliver with its reason.
 *
 * The password is write-only. The server reports whether one is stored, never
 * the material, so the input starts empty on every load and an omitted
 * password on save means "leave the stored one alone".
 */

import type { ActionErrorValue } from '@mustardseednetworks/ui-shared/ActionError';
import { useEffect, useState } from 'react';
import { api } from '../api';
import { useApiActionError } from '../components/ui/ApiActionError';
import type { MailRelay } from '../lib/destinations';
import { LogComponents, logger } from '../lib/logger';
import type { SettingsResponse } from '../types/generated/settings-response';
import type { SaveStatus } from '../types/settings';

/** How the relay connection is encrypted. There is no plaintext mode. */
export type AlertEmailTLS = 'starttls' | 'tls';

/** The relay as the section edits it. */
export interface AlertEmailSettings {
  /** Bare host name; empty turns email off. */
  host: string;
  /** 0 means the TLS mode's submission port (587 or 465). */
  port: number;
  tls: AlertEmailTLS;
  /** Empty for a relay that admits by address. */
  username: string;
  /** Newly entered password; empty means leave the stored one alone. */
  password: string;
  /** Whether a password is already stored. */
  passwordSet: boolean;
  /** The stored password cannot be decrypted, so nothing is sent. */
  passwordNeedsReentry: boolean;
  /** The relay the stored password was entered for. */
  passwordRelay: MailRelay;
  from: string;
  /** Recipients as typed: comma or newline separated. */
  to: string;
}

interface UseAlertEmailSettingsResult {
  email: AlertEmailSettings;
  setEmail: React.Dispatch<React.SetStateAction<AlertEmailSettings>>;
  /** Whether the stored relay has been asked for; its answer replaces what was typed before. */
  loaded: boolean;
  status: SaveStatus;
  /** The server's reason when a save was refused, for display. */
  error: ActionErrorValue | null;
  save: () => Promise<void>;
}

export const EMPTY_ALERT_EMAIL: AlertEmailSettings = {
  host: '',
  port: 0,
  tls: 'starttls',
  username: '',
  password: '',
  passwordSet: false,
  passwordNeedsReentry: false,
  passwordRelay: { host: '', port: 0, tls: 'starttls' },
  from: '',
  to: '',
};

/** Splits the recipients field into addresses, dropping empty entries. */
export function parseRecipients(to: string): string[] {
  return to
    .split(/[,\n]/)
    .map((addr) => addr.trim())
    .filter((addr) => addr !== '');
}

export function useAlertEmailSettings(): UseAlertEmailSettingsResult {
  const [email, setEmail] = useState<AlertEmailSettings>(EMPTY_ALERT_EMAIL);
  const [loaded, setLoaded] = useState(false);
  const [status, setStatus] = useState<SaveStatus>('idle');
  const action = useApiActionError([email]);

  const load = async (): Promise<void> => {
    await api
      .get<SettingsResponse>('/api/v1/settings')
      .then((data) => {
        const stored = data.alerts.email;
        const relay: MailRelay = {
          host: stored.host,
          port: stored.port,
          // The server stores an empty mode as starttls.
          tls: stored.tls === 'tls' ? 'tls' : 'starttls',
        };
        setEmail({
          ...relay,
          passwordRelay: relay,
          username: stored.username,
          password: '',
          passwordSet: stored.passwordSet,
          passwordNeedsReentry: stored.passwordNeedsReentry,
          from: stored.from,
          to: stored.to.join(', '),
        });
      })
      .catch((err: unknown) => {
        logger.error(LogComponents.CONFIG, 'Failed to fetch alert email settings', err);
      })
      .finally(() => setLoaded(true));
  };

  const save = async (): Promise<void> => {
    setStatus('saving');
    const payload: {
      host: string;
      port: number;
      tls: AlertEmailTLS;
      username: string;
      from: string;
      to: string[];
      password?: string;
    } = {
      host: email.host.trim(),
      port: email.port,
      tls: email.tls,
      username: email.username.trim(),
      from: email.from.trim(),
      to: parseRecipients(email.to),
    };
    // An untouched password is omitted: the server keeps the stored one.
    if (email.password !== '') {
      payload.password = email.password;
    }
    const result = await action.run(() =>
      api.put('/api/v1/settings', { alerts: { email: payload } }),
    );
    if (!result.ok) {
      setStatus('idle');
      return;
    }
    setStatus('saved');
    // The password has left the browser; drop it so a later save does not
    // resend it. The server keeps a password only beside a username on a
    // configured relay.
    setEmail((current) => ({
      ...current,
      password: '',
      passwordRelay: { host: payload.host, port: payload.port, tls: payload.tls },
      passwordSet:
        payload.host !== '' &&
        payload.username !== '' &&
        (current.password !== '' || current.passwordSet),
      passwordNeedsReentry:
        payload.host !== '' &&
        payload.username !== '' &&
        current.password === '' &&
        current.passwordNeedsReentry,
    }));
    setTimeout(() => setStatus('idle'), 2000);
  };

  // Loaded on mount, like the other explicit-save sections: it has nothing to
  // synchronise with the drawer's auto-saving ones.
  useEffect((): void => {
    load().catch((err: unknown) => {
      logger.error(LogComponents.CONFIG, 'Unexpected alert settings failure', err);
    });
  }, [load]);

  return { email, setEmail, loaded, status, error: action.error, save };
}
