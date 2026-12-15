import { isStepUpGrant, type StepUpGrant } from '@mustardseednetworks/auth-ui/stepup';
import { api } from './client';

/**
 * Re-checks the signed-in user's password for one host action (D-SEED-124).
 * A wrong password is a 403 on the `password` field and counts toward the
 * account lock like a failed sign-in.
 */
export async function requestStepUp(password: string): Promise<StepUpGrant> {
  const grant: unknown = await api.post<unknown>('/api/v1/auth/step-up', { password });
  if (!isStepUpGrant(grant)) {
    throw new Error('The step-up answer carried no token.');
  }
  return grant;
}
