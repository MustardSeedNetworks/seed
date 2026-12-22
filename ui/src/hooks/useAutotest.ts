/**
 * useAutotest — run AutoTest through the jobs spine and read its records
 * (seed#4132).
 *
 * A run is an `autotest` job (ADR-0005): POST /api/v1/jobs, tracked over the
 * shared event stream, whose result is the finished Report. Every completed
 * run is also kept as a record, so the record list is re-read when a run
 * succeeds rather than patched locally.
 */
import { toApiError } from '@mustardseednetworks/auth-ui/errors';
import type { ActionErrorValue } from '@mustardseednetworks/ui-shared/ActionError';
import { useCallback, useEffect, useRef, useState } from 'react';
import { api } from '../api/client';
import { jobFailure } from '../lib/jobFailure';
import { cancelJob, submitJob } from '../lib/jobsClient';
import type { Spec as AutotestSpec } from '../types/generated/autotest-request';
import type { Report } from '../types/generated/autotest-response';
import type { AutotestResultListResponse } from '../types/generated/autotest-result-list-response';
import type { JobResponse } from '../types/generated/job-response';
import { useJobEvents } from './useJobEvents';

export type AutotestRunState = 'idle' | 'running' | 'complete' | 'failed' | 'cancelled';

export interface AutotestRun {
  state: AutotestRunState;
  /** Empty until the submitted run is accepted; it cannot be cancelled before. */
  jobId: string;
  /** 0–1, as the job reports it after each stage. */
  progress: number;
  error: ActionErrorValue | null;
}

export interface UseAutotestReturn {
  run: AutotestRun;
  /** The report of the run this page started, once it succeeds. */
  report: Report | null;
  records: Report[] | null;
  recordsError: ActionErrorValue | null;
  start: (spec: AutotestSpec) => Promise<void>;
  cancel: () => Promise<void>;
}

const IDLE: AutotestRun = { state: 'idle', jobId: '', progress: 0, error: null };

function isReport(result: unknown): result is Report {
  return (
    typeof result === 'object' &&
    result !== null &&
    typeof (result as { verdict?: unknown }).verdict === 'string' &&
    Array.isArray((result as { stages?: unknown }).stages)
  );
}

function runFromJob(job: JobResponse): AutotestRun {
  switch (job.state) {
    case 'succeeded':
      return { state: 'complete', jobId: job.id, progress: 1, error: null };
    case 'failed':
      return { state: 'failed', jobId: job.id, progress: job.progress, error: jobFailure(job) };
    case 'cancelled':
      return { state: 'cancelled', jobId: job.id, progress: job.progress, error: null };
    default:
      return { state: 'running', jobId: job.id, progress: job.progress, error: null };
  }
}

export function useAutotest(): UseAutotestReturn {
  const [run, setRun] = useState<AutotestRun>(IDLE);
  const [report, setReport] = useState<Report | null>(null);
  const [records, setRecords] = useState<Report[] | null>(null);
  const [recordsError, setRecordsError] = useState<ActionErrorValue | null>(null);
  const jobIdRef = useRef('');

  const loadRecords = useCallback(async (): Promise<void> => {
    try {
      const resp = await api.get<AutotestResultListResponse>('/api/v1/autotest/results');
      setRecords(resp.results);
      setRecordsError(null);
    } catch (err) {
      setRecordsError(toApiError(err));
    }
  }, []);

  useEffect(() => {
    void loadRecords();
  }, [loadRecords]);

  const applyJob = (job: JobResponse): void => {
    setRun(runFromJob(job));
    if (job.state === 'succeeded' && isReport(job.result)) {
      setReport(job.result);
      void loadRecords();
    }
  };

  useJobEvents((job: JobResponse) => {
    if (job.id === jobIdRef.current) {
      applyJob(job);
    }
  });

  const start = async (spec: AutotestSpec): Promise<void> => {
    jobIdRef.current = '';
    setRun({ state: 'running', jobId: '', progress: 0, error: null });
    try {
      const job = await submitJob({ kind: 'autotest', params: spec });
      jobIdRef.current = job.id;
      applyJob(job);
    } catch (err) {
      jobIdRef.current = '';
      setRun({ state: 'failed', jobId: '', progress: 0, error: toApiError(err) });
    }
  };

  const cancel = async (): Promise<void> => {
    const id = jobIdRef.current;
    if (!id) {
      return;
    }
    try {
      applyJob(await cancelJob(id));
    } catch (err) {
      setRun((prev) => ({ ...prev, error: toApiError(err) }));
    }
  };

  return { run, report, records, recordsError, start, cancel };
}
