/**
 * useDashboardLayout reads and saves the signed-in user's own dashboard
 * layout (UI-SEED-22). Every role may arrange their own dashboard; the path
 * names no user, so one user's save never touches another's.
 */

import { toApiError } from '@mustardseednetworks/auth-ui/errors';
import type { ActionErrorValue } from '@mustardseednetworks/ui-shared/ActionError';
import { useEffect, useState } from 'react';
import { api } from '../api';
import type { DashboardLayout } from '../types/generated/dashboard-layout';
import type { DashboardLayoutRequest } from '../types/generated/dashboard-layout-request';

const dashboardEndpoint = '/api/v1/users/me/dashboard';

export interface UseDashboardLayoutResult {
  /** The stored layout, or null until the read settles. */
  layout: DashboardLayout | null;
  /** Why the stored layout could not be read. */
  error: ActionErrorValue | null;
  /** Replaces the stored layout; resolves to the refusal, or null. */
  save: (widgets: string[]) => Promise<ActionErrorValue | null>;
}

export function useDashboardLayout(): UseDashboardLayoutResult {
  const [layout, setLayout] = useState<DashboardLayout | null>(null);
  const [error, setError] = useState<ActionErrorValue | null>(null);

  useEffect(() => {
    let cancelled = false;
    api
      .get<DashboardLayout>(dashboardEndpoint)
      .then((body) => {
        if (!cancelled) {
          setLayout(body);
        }
      })
      .catch((err: unknown) => {
        if (!cancelled) {
          setError(toApiError(err));
        }
      });
    return (): void => {
      cancelled = true;
    };
  }, []);

  const save = async (widgets: string[]): Promise<ActionErrorValue | null> => {
    const body: DashboardLayoutRequest = { widgets };
    try {
      setLayout(await api.put<DashboardLayout>(dashboardEndpoint, body));
    } catch (err) {
      return toApiError(err);
    }
    setError(null);
    return null;
  };

  return { layout, error, save };
}
