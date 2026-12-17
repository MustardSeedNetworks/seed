/**
 * jobFailure: the ActionErrorValue for a job that ended without succeeding.
 *
 * A failed job answers 200 with `error`, `errorCode` and `errorHint` in the
 * body rather than a thrown ApiError, so the card builds the value itself and
 * renders it with the same ApiActionError as a rejected request.
 */

import type { ActionErrorValue } from '@mustardseednetworks/ui-shared/ActionError';
import i18n from '../i18n';
import type { JobResponse } from '../types/generated/job-response';

export function jobFailure(job: JobResponse): ActionErrorValue {
  const hint = job.errorHint || (job.error ? '' : i18n.t('actionError.jobFailedHint'));
  return {
    message: job.error || i18n.t('actionError.jobFailed'),
    ...(hint ? { hint } : {}),
    ...(job.errorCode ? { code: job.errorCode } : {}),
  };
}
