import { responseToApiError } from '@mustardseednetworks/auth-ui/errors';
import { isSetupStatus, type SetupStatus } from '@mustardseednetworks/auth-ui/firstrun';

const API_BASE: string = import.meta.env.VITE_API_BASE || '';

/**
 * GET /api/v1/setup/status. A refusal, the 503 of an install that could not
 * write its setup code included, rejects with the daemon's message and next
 * step for the wizard to show beside Retry.
 */
export async function fetchSetupStatus(signal?: AbortSignal): Promise<SetupStatus> {
  const response = await fetch(`${API_BASE}/api/v1/setup/status`, signal ? { signal } : {});
  if (!response.ok) {
    throw await responseToApiError(response);
  }
  const body: unknown = await response.json();
  if (!isSetupStatus(body)) {
    throw new Error('The setup status answer is not a setup status.');
  }
  return body;
}
