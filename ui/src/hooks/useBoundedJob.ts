/**
 * useBoundedJob — run one bounded job through the jobs spine and keep what it
 * found when the operator stops it.
 *
 * POST /jobs starts the job, the job event stream reports its end (GET
 * /jobs/{id} fills what the stream missed), and DELETE /jobs/{id} stops it
 * early. Most kinds this serves keep what they recorded when stopped, so a stop
 * ends in `succeeded` with a partial result. One with nothing to keep ends in
 * `cancelled`, which is idle again after a stop asked for here.
 */

import { toApiError } from '@mustardseednetworks/auth-ui/errors';
import type { ActionErrorValue } from '@mustardseednetworks/ui-shared/ActionError';
import { useEffect, useRef, useState } from 'react';
import { jobFailure } from '../lib/jobFailure';
import { cancelJob, getJob, submitJob } from '../lib/jobsClient';
import { LogComponents, logger } from '../lib/logger';
import type { JobResponse } from '../types/generated/job-response';
import { useJobEvents } from './useJobEvents';

/**
 * The card's view of one run. `starting` covers the POST, `stopping` the wait
 * between the stop request and the job's end.
 */
export type BoundedJobState<Result> =
  | { phase: 'idle' }
  | { phase: 'starting' }
  | { phase: 'running'; jobId: string; stopFailed?: boolean; detail?: unknown }
  | { phase: 'stopping'; jobId: string }
  | { phase: 'finished'; result: Result }
  | { phase: 'failed'; error: ActionErrorValue };

export interface UseBoundedJobReturn<Request, Result> {
  state: BoundedJobState<Result>;
  start: (request: Request) => Promise<void>;
  stop: () => Promise<void>;
}

export function useBoundedJob<Request, Result>(
  kind: string,
  isResult: (result: unknown) => result is Result,
): UseBoundedJobReturn<Request, Result> {
  const [state, setState] = useState<BoundedJobState<Result>>({ phase: 'idle' });
  const jobIdRef = useRef('');
  // Counts the stream's reports on this job, so a re-read knows it is outdated.
  const heardRef = useRef(0);

  const apply = (job: JobResponse): void => {
    if (job.id !== jobIdRef.current) {
      return;
    }
    switch (job.state) {
      case 'succeeded':
        jobIdRef.current = '';
        setState(
          isResult(job.result)
            ? { phase: 'finished', result: job.result }
            : { phase: 'failed', error: jobFailure({ ...job, state: 'failed' }) },
        );
        return;
      case 'failed':
        jobIdRef.current = '';
        setState({ phase: 'failed', error: jobFailure(job) });
        return;
      case 'cancelled':
        jobIdRef.current = '';
        setState((prev) =>
          prev.phase === 'stopping'
            ? { phase: 'idle' }
            : { phase: 'failed', error: jobFailure(job) },
        );
        return;
      default:
        // `detail` is the kind's structured progress (phase, live value); the
        // runner publishes it while the job runs.
        setState((prev) =>
          prev.phase === 'stopping'
            ? prev
            : { phase: 'running', jobId: job.id, detail: job.detail },
        );
    }
  };

  // The stream is live-only: a change published before it connects, or while
  // it reconnects, is never delivered. The runner's own answer is to re-read
  // the job, so the hook does that whenever it may have missed one.
  const resync = async (): Promise<void> => {
    const jobId = jobIdRef.current;
    if (!jobId) {
      return;
    }
    const heard = heardRef.current;
    try {
      const job = await getJob(jobId);
      // What the stream said meanwhile is newer, and it does not say it again.
      if (heardRef.current === heard) {
        apply(job);
      }
    } catch (err) {
      // Not an action the operator took; the next stream event or re-sync will
      // bring the job's state.
      logger.error(LogComponents.APP, `Re-reading job ${jobId} failed`, err);
    }
  };

  const { status: streamStatus } = useJobEvents((job) => {
    if (job.id === jobIdRef.current) {
      heardRef.current += 1;
    }
    apply(job);
  });

  useEffect(() => {
    if (streamStatus === 'open') {
      void resync();
    }
  }, [streamStatus, resync]);

  const start = async (request: Request): Promise<void> => {
    setState({ phase: 'starting' });
    try {
      const job = await submitJob({ kind, params: request });
      jobIdRef.current = job.id;
      apply(job);
    } catch (err) {
      jobIdRef.current = '';
      setState({ phase: 'failed', error: toApiError(err) });
      return;
    }
    // A job that ends within the POST's round trip has already published
    // its end.
    await resync();
  };

  const stop = async (): Promise<void> => {
    const jobId = jobIdRef.current;
    if (!jobId) {
      return;
    }
    const detail = state.phase === 'running' ? state.detail : undefined;
    setState({ phase: 'stopping', jobId });
    try {
      // A job that ended as the stop was sent answers with its end.
      apply(await cancelJob(jobId));
    } catch (err) {
      // The job is still running, so the operator can try again.
      logger.error(LogComponents.APP, `Stopping job ${jobId} failed`, err);
      setState({ phase: 'running', jobId, stopFailed: true, detail });
    }
  };

  return { state, start, stop };
}
