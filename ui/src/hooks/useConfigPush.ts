/**
 * Data hooks for configuration push (P-D3): turning it on for a device, the
 * device's plans, and the two jobs that plan and apply a change.
 */

import { useQuery, useQueryClient } from '@tanstack/react-query';
import { api } from '../api/client';
import type {
  PushApplyResult,
  PushPlan,
  PushPlanList,
  PushPlanRequest,
  PushPlanResult,
} from '../types/deviceConfigs';
import type { JobResponse } from '../types/generated/job-response';
import { type JobRunState, type UseJobRunResult, useJobRun } from './useJobRun';

const PUSHES = '/api/v1/device-config-pushes';

function pushPath(targetId: string): string {
  return `/api/v1/device-config-targets/${encodeURIComponent(targetId)}/push`;
}

export function enableConfigPush(targetId: string, credentialsId: string): Promise<void> {
  return api.put<void>(pushPath(targetId), { credentialsId });
}

export function disableConfigPush(targetId: string): Promise<void> {
  return api.delete<void>(pushPath(targetId));
}

export function planConfigPush(request: PushPlanRequest): Promise<JobResponse> {
  return api.post<JobResponse>(PUSHES, request);
}

/** The hash names the diff that was read, so nothing else can be applied. */
export function applyConfigPush(plan: PushPlan): Promise<JobResponse> {
  return api.post<JobResponse>(`${PUSHES}/${encodeURIComponent(plan.id)}/apply`, {
    planSha256: plan.diffSha256,
  });
}

/** A device's plans, newest first, without their diffs. */
export function usePushPlans(targetId: string) {
  return useQuery({
    queryKey: ['config-pushes', targetId],
    queryFn: () => api.get<PushPlanList>(`${PUSHES}?targetId=${encodeURIComponent(targetId)}`),
  });
}

/** One plan with its diff. The daemon records each read of it. */
export function usePushPlan(plan: PushPlan) {
  return useQuery({
    queryKey: ['config-push', plan.id],
    queryFn: () => api.get<PushPlan>(`${PUSHES}/${encodeURIComponent(plan.id)}`),
    // A plan's diff never changes, so it is read once.
    staleTime: Number.POSITIVE_INFINITY,
  });
}

/** Follows a plan or apply job and re-reads the device's plans when it ends. */
export function usePushJob<T extends PushPlanResult | PushApplyResult>(
  targetId: string,
  onFinished: (state: JobRunState<T>) => void,
  stoppedHint?: string,
): UseJobRunResult<T> {
  const client = useQueryClient();
  return useJobRun<T>(
    hasOutcome,
    (state) => {
      void client.invalidateQueries({ queryKey: ['config-pushes', targetId] });
      onFinished(state);
    },
    stoppedHint,
  );
}

function hasOutcome<T>(value: unknown): value is T {
  return typeof value === 'object' && value !== null && 'outcome' in value;
}
