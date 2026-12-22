/**
 * useOptInSettings loads and saves an opt-in outside connection (the EoX feed,
 * a vendor's management API). Owner decision 2026-10-14: each is off until an
 * admin answers on, and "no" is the default answer, so an unanswered setting
 * edits as off.
 */

import { toApiError } from '@mustardseednetworks/auth-ui/errors';
import type { ActionErrorValue } from '@mustardseednetworks/ui-shared/ActionError';
import { useEffect, useState } from 'react';
import { api } from '../api';
import { useApiActionError } from '../components/ui/ApiActionError';
import type { SaveStatus } from '../types/settings';

export interface OptInSettings<Stored, Draft> {
  /** What the server holds, or null until it has loaded. */
  stored: Stored | null;
  draft: Draft;
  setDraft: React.Dispatch<React.SetStateAction<Draft>>;
  status: SaveStatus;
  /** Why the load or the last save failed, for display. */
  error: string;
  /** The last save's failure with its next step and request id, until the draft changes. */
  failure: ActionErrorValue | null;
  /** Saves the draft; resolves true once the server has accepted it. */
  save: () => Promise<boolean>;
}

/** draftOf(null) is the draft before the setting has loaded. */
export function useOptInSettings<Stored, Draft, Update>(
  path: string,
  draftOf: (stored: Stored | null) => Draft,
  updateOf: (draft: Draft) => Update,
): OptInSettings<Stored, Draft> {
  const [stored, setStored] = useState<Stored | null>(null);
  const [draft, setDraft] = useState<Draft>(() => draftOf(null));
  const [status, setStatus] = useState<SaveStatus>('idle');
  const [error, setError] = useState('');
  const action = useApiActionError([draft]);

  useEffect((): void => {
    api
      .get<Stored>(path)
      .then((response) => {
        setStored(response);
        setDraft(draftOf(response));
      })
      .catch((err: unknown) => setError(toApiError(err).message));
  }, [path, draftOf]);

  const save = async (): Promise<boolean> => {
    setStatus('saving');
    setError('');
    const result = await action.run(() => api.put<Stored>(path, updateOf(draft)));
    if (!result.ok) {
      setStatus('error');
      setError(result.error.message);
      return false;
    }
    setStored(result.value);
    setDraft(draftOf(result.value));
    setStatus('saved');
    setTimeout(() => setStatus('idle'), 2000);
    return true;
  };

  return { stored, draft, setDraft, status, error, failure: action.error, save };
}
