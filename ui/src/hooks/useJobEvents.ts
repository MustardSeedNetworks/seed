/**
 * useJobEvents — subscribe to the unified job event stream.
 *
 * The backend multiplexes every job lifecycle transition (queued →
 * running → succeeded/failed/cancelled) onto one SSE stream at
 * /api/v1/jobs/events as named `job` frames whose data is a JobResponse
 * (handlers_jobs.go). This hook opens that stream once and invokes
 * `onJob` for each frame; openEventStream keeps it open.
 *
 * It is the read side of the jobs spine: callers submit work with
 * jobsClient.submitJob and observe progress/completion here, rather than
 * polling per-job. A single stream serves all in-flight jobs, so mount
 * one subscription and route by job id at the callback.
 */

import { useEffect, useRef, useState } from 'react';
import { type EventStreamState, openEventStream } from '../lib/eventStream';
import { LogComponents, logger } from '../lib/logger';
import type { JobResponse } from '../types/generated/job-response';

/** Path of the multiplexed job event stream. */
const JOBS_EVENTS_URL = '/api/v1/jobs/events';

/** Connection status of the job event stream. */
export type JobEventsStatus = EventStreamState;

/**
 * useJobEvents opens the job SSE stream and calls `onJob` for every
 * state-change frame. Returns the live connection status. The callback
 * is held in a ref so changing it does not tear down the stream.
 */
export function useJobEvents(onJob: (job: JobResponse) => void): { status: JobEventsStatus } {
  const [status, setStatus] = useState<JobEventsStatus>('connecting');

  // Hold the callback in a ref so a new function identity each render
  // does not re-open the EventSource (the effect deliberately has no deps).
  const onJobRef = useRef(onJob);
  useEffect(() => {
    onJobRef.current = onJob;
  }, [onJob]);

  useEffect(
    () =>
      openEventStream(JOBS_EVENTS_URL, {
        on: {
          job: (event) => {
            try {
              const job = JSON.parse(event.data) as JobResponse;
              onJobRef.current(job);
            } catch (error) {
              logger.error(LogComponents.SSE, 'Failed to parse job event', error, {
                data: event.data,
              });
            }
          },
        },
        onState: setStatus,
      }),
    [],
  );

  return { status };
}
