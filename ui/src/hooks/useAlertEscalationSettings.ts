/**
 * useAlertEscalationSettings
 *
 * Loads and saves the per-rule escalation ladders (P-B2, #3186) through the
 * main settings endpoint. Like the webhook section it saves on an explicit
 * action: the server replaces the whole list and refuses a ladder that could
 * not run, so a debounced write of a half-built stage would only be refused.
 *
 * The rule picker offers the rules alerts in the inbox carry. A ladder may
 * still name a rule that has not fired yet; the server is the judge of what
 * runs.
 */

import { toApiError } from '@mustardseednetworks/auth-ui/errors';
import type { ActionErrorValue } from '@mustardseednetworks/ui-shared/ActionError';
import { useEffect, useState } from 'react';
import { api } from '../api';
import { useApiActionError } from '../components/ui/ApiActionError';
import { compareUtf16 } from '../lib/compareUtf16';
import { LogComponents, logger } from '../lib/logger';
import type { AlertListResponse } from '../types/generated/alert-list-response';
import type {
  EscalationLadder,
  EscalationStage,
  SettingsResponse,
} from '../types/generated/settings-response';
import type { SaveStatus } from '../types/settings';

export const ESCALATION_CHANNELS = ['webhook', 'email', 'syslog', 'trap'] as const;

export type EscalationChannel = (typeof ESCALATION_CHANNELS)[number];

/** Mirrors the server's escalation.MaxStages. */
export const MAX_ESCALATION_STAGES = 5;

/**
 * A ladder and its stages being edited. The ids are list keys only, so
 * removing a ladder or a stage does not hand its inputs to the next one; they
 * never reach the server.
 */
export interface EscalationStageDraft extends EscalationStage {
  id: number;
}

export interface EscalationLadderDraft {
  id: number;
  rule: string;
  stages: EscalationStageDraft[];
  repeatSeconds: number;
}

let lastDraftId = 0;

function draftId(): number {
  lastDraftId += 1;
  return lastDraftId;
}

export function stageDraft(stage: EscalationStage): EscalationStageDraft {
  return { ...stage, id: draftId() };
}

export function toDraft(ladder: EscalationLadder): EscalationLadderDraft {
  return { ...ladder, id: draftId(), stages: ladder.stages.map(stageDraft) };
}

/** Five minutes after the alert, on the webhook: the common first step. */
export function newLadderDraft(): EscalationLadderDraft {
  return toDraft({
    rule: '',
    stages: [{ afterSeconds: 300, channels: ['webhook'] }],
    repeatSeconds: 0,
  });
}

interface UseAlertEscalationSettingsResult {
  ladders: EscalationLadderDraft[];
  setLadders: React.Dispatch<React.SetStateAction<EscalationLadderDraft[]>>;
  /** Distinct rules carried by alerts in the inbox, sorted. */
  ruleOptions: string[];
  status: SaveStatus;
  /** The server's reason when a save was refused, for display. */
  error: ActionErrorValue | null;
  /** The stored ladders have arrived; editing before then would be overwritten. */
  loaded: boolean;
  /** Why the stored ladders could not be read. */
  loadError: ActionErrorValue | null;
  save: () => Promise<void>;
}

export function useAlertEscalationSettings(): UseAlertEscalationSettingsResult {
  const [ladders, setLadders] = useState<EscalationLadderDraft[]>([]);
  const [ruleOptions, setRuleOptions] = useState<string[]>([]);
  const [status, setStatus] = useState<SaveStatus>('idle');
  const [loaded, setLoaded] = useState(false);
  const [loadError, setLoadError] = useState<ActionErrorValue | null>(null);
  const action = useApiActionError([ladders]);

  const load = async (): Promise<void> => {
    await Promise.all([
      api
        .get<SettingsResponse>('/api/v1/settings')
        .then((data) => {
          setLadders(data.alerts.escalations.map(toDraft));
          setLoaded(true);
        })
        .catch((err: unknown) => {
          logger.error(LogComponents.CONFIG, 'Failed to fetch alert escalation settings', err);
          setLoadError(toApiError(err));
        }),
      api
        .get<AlertListResponse>('/api/v1/alerts?limit=1000')
        .then((data) => {
          const rules = new Set<string>();
          for (const alert of data.alerts) {
            if (alert.rule) {
              rules.add(alert.rule);
            }
          }
          setRuleOptions([...rules].sort(compareUtf16));
        })
        .catch((err: unknown) => {
          logger.error(LogComponents.CONFIG, 'Failed to fetch alert rules', err);
        }),
    ]);
  };

  const save = async (): Promise<void> => {
    setStatus('saving');
    const escalations: EscalationLadder[] = ladders.map(({ rule, stages, repeatSeconds }) => ({
      rule: rule.trim(),
      stages: stages.map(({ afterSeconds, channels }) => ({ afterSeconds, channels })),
      repeatSeconds,
    }));
    const result = await action.run(() => api.put('/api/v1/settings', { alerts: { escalations } }));
    if (!result.ok) {
      setStatus('idle');
      return;
    }
    setStatus('saved');
    setTimeout(() => setStatus('idle'), 2000);
  };

  useEffect((): void => {
    load().catch((err: unknown) => {
      logger.error(LogComponents.CONFIG, 'Unexpected alert settings failure', err);
    });
  }, [load]);

  return { ladders, setLadders, ruleOptions, status, error: action.error, loaded, loadError, save };
}
