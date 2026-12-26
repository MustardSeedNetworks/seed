/**
 * useJobRun starts a daemon job and follows it to its end: the shared state
 * behind an action that answers 202 with a job (a backup run, a push plan, an
 * image staging).
 */

import { toApiError } from '@mustardseednetworks/auth-ui/errors';
import type { ActionErrorValue } from '@mustardseednetworks/ui-shared/ActionError';
import { useEffect, useEffectEvent, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { getJob, isTerminalJobState } from '../lib/jobsClient';
import { LogComponents, logger } from '../lib/logger';
import type { JobResponse } from '../types/generated/job-response';
import { useJobEvents } from './useJobEvents';

export type JobRunState<T> =
  | { kind: 'idle' }
  | { kind: 'running'; jobId: string }
  | { kind: 'finished'; result: T }
  | { kind: 'failed'; error: ActionErrorValue };

export interface UseJobRunResult<T> {
  run: JobRunState<T>;
  /** Submits the job. A refused submission is a failed run. */
  start: (submit: () => Promise<JobResponse>) => Promise<void>;
}

/**
 * onFinished is called when the job ends, however it ends. stoppedHint is the
 * next step when the job was stopped, by somebody or because Seed stopped.
 */
export function useJobRun<T>(
  isResult: (value: unknown) => value is T,
  onFinished: (state: JobRunState<T>) => void,
  stoppedHint?: string,
): UseJobRunResult<T> {
  const { t } = useTranslation('common');
  const [run, setRun] = useState<JobRunState<T>>({ kind: 'idle' });
  const runningId = run.kind === 'running' ? run.jobId : null;

  const settle = (job: JobResponse): void => {
    if (job.id !== runningId || !isTerminalJobState(job.state)) {
      return;
    }
    const ended: JobRunState<T> =
      job.state === 'succeeded' && isResult(job.result)
        ? { kind: 'finished', result: job.result }
        : {
            kind: 'failed',
            error:
              job.state === 'cancelled'
                ? withHint(t('status.jobStopped'), stoppedHint)
                : withHint(job.error || job.state, job.errorHint),
          };
    setRun(ended);
    onFinished(ended);
  };

  const { status } = useJobEvents(settle);
  const settleRead = useEffectEvent(settle);

  // The stream only carries what happens while it is open. Read the job once
  // it has an id, and again after a reconnect, in case it ended unseen.
  useEffect(() => {
    if (runningId === null || status !== 'open') {
      return;
    }
    let cancelled = false;
    getJob(runningId)
      .then((job) => {
        if (!cancelled) {
          settleRead(job);
        }
      })
      .catch((err: unknown) => {
        // The stream is still open and reports the end.
        logger.warn(LogComponents.APP, 'Reading a running job failed', err);
      });
    return (): void => {
      cancelled = true;
    };
  }, [runningId, status]);

  const start = async (submit: () => Promise<JobResponse>): Promise<void> => {
    try {
      const job = await submit();
      setRun({ kind: 'running', jobId: job.id });
    } catch (err: unknown) {
      setRun({ kind: 'failed', error: toApiError(err) });
    }
  };

  return { run, start };
}

function withHint(message: string, hint: string | undefined): ActionErrorValue {
  return hint ? { message, hint } : { message };
}
