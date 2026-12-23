/**
 * useLifecycleFeed loads and saves the opt-in EoX feed (P-D9, UI-SEED-47). The
 * client secret is write-only: the server reports whether one is stored, and
 * an empty secret on save keeps it.
 */

import type { LifecycleFeedResponse } from '../types/generated/lifecycle-feed-response';
import type { LifecycleFeedUpdate } from '../types/generated/lifecycle-feed-update';
import { type OptInSettings, useOptInSettings } from './useOptInSettings';

/** The feed as the section edits it. */
export interface FeedDraft {
  choice: LifecycleFeedUpdate['choice'];
  endpoint: string;
  tokenUrl: string;
  clientId: string;
  /** Newly entered secret; empty means keep the stored one. */
  clientSecret: string;
  clearClientSecret: boolean;
}

function draftOf(stored: LifecycleFeedResponse | null): FeedDraft {
  return {
    choice: stored?.choice === 'on' ? 'on' : 'off',
    endpoint: stored?.endpoint ?? '',
    tokenUrl: stored?.tokenUrl ?? '',
    clientId: stored?.clientId ?? '',
    clientSecret: '',
    clearClientSecret: false,
  };
}

function updateOf(draft: FeedDraft): LifecycleFeedUpdate {
  return {
    choice: draft.choice,
    endpoint: draft.endpoint.trim(),
    tokenUrl: draft.tokenUrl.trim(),
    clientId: draft.clientId.trim(),
    ...(draft.clientSecret === '' ? {} : { clientSecret: draft.clientSecret }),
    ...(draft.clientSecret === '' && draft.clearClientSecret ? { clearClientSecret: true } : {}),
  };
}

export function useLifecycleFeed(): OptInSettings<LifecycleFeedResponse, FeedDraft> {
  return useOptInSettings('/api/v1/lifecycle/feed', draftOf, updateOf);
}
