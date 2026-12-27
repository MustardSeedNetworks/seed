/**
 * AUTO-GENERATED FILE. DO NOT EDIT BY HAND.
 *
 * Regenerate with: `npm run gen-types` (or `make schema && npm run gen-types`
 * after Go DTO changes). The schema source of truth lives at
 * docs/schemas/api/; the Go DTO source lives at internal/api/.
 */
export interface UpdateResponse {
  settings: UpdateSettings;
  availability: UpdateAvailability | null;
  lastAttempt: UpdateAttempt | null;
  undone: UndoneUpdate | null;
  requestPending: boolean;
  runActive: boolean;
  rollback: UpdateRollback | null;
  updater: UpdaterDown | null;
}
export interface UpdateSettings {
  mode: 'off' | 'check' | 'automatic';
  source: string;
}
export interface UpdateAvailability {
  checkedAt: string;
  running: string;
  latest?: string;
  available: boolean;
  notesUrl?: string;
  failed: boolean;
  error?: string;
}
export interface UpdateAttempt {
  at: string;
  outcome:
    | 'installed'
    | 'up_to_date'
    | 'rolled_back'
    | 'failed'
    | 'run_active'
    | 'reverted'
    | 'rollback_refused'
    | 'held'
    | 'unsettled';
  from: string;
  to?: string;
  error?: string;
  cause?: 'start_limit' | 'start_silent' | 'cut_short' | 'no_room' | 'in_use' | 'failed';
  process?: number;
  cutShort: boolean;
  waiting: boolean;
  detailsHidden?: boolean;
}
export interface UndoneUpdate {
  version: string;
  at: string;
  cause: 'start_limit' | 'start_silent' | 'cut_short' | 'no_room' | 'failed';
  held: boolean;
  until?: string;
  room?: number;
}
export interface UpdateRollback {
  version: string;
  replacedBy: string;
  at: string;
}
export interface UpdaterDown {
  state: 'missing' | 'off' | 'failed' | 'unavailable';
  name?: string;
  fix?: string;
  log?: string;
  shell?: 'posix' | 'powershell-admin';
}
