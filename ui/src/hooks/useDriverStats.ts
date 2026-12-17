/**
 * useDriverStats — the NIC driver's own error counters (#416).
 *
 * Linux only. The endpoint refuses elsewhere with a 501 naming the reason, and
 * the card is wrapped in <FeatureUnavailable> so an operator on macOS sees that
 * explanation rather than an empty table.
 */

import { toApiError } from '@mustardseednetworks/auth-ui/errors';
import type { ActionErrorValue } from '@mustardseednetworks/ui-shared/ActionError';
import { useEffect, useState } from 'react';
import { api } from '../api';
import { LogComponents, logger } from '../lib/logger';
import type { CuratedCounter, DriverStatsResponse } from '../types/generated/driver-stats-response';

interface DriverStats {
  counters: CuratedCounter[];
  total: number;
  loading: boolean;
  error: ActionErrorValue | null;
  refresh: () => Promise<void>;
}

export function useDriverStats(interfaceName?: string): DriverStats {
  const [counters, setCounters] = useState<CuratedCounter[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<ActionErrorValue | null>(null);

  const refresh = async (): Promise<void> => {
    setLoading(true);
    setError(null);
    const query = interfaceName ? `?interface=${encodeURIComponent(interfaceName)}` : '';
    await api
      .get<DriverStatsResponse>(`/api/v1/telemetry/interface/driver-stats${query}`)
      .then((stats) => {
        setCounters(stats?.counters ?? []);
        setTotal(stats?.total ?? 0);
      })
      .catch((err: unknown) => {
        setError(toApiError(err));
        logger.error(LogComponents.NETWORK, 'Failed to read driver statistics', err);
      });
    setLoading(false);
  };

  useEffect(() => {
    refresh().catch((err: unknown) => {
      logger.error(LogComponents.NETWORK, 'Refresh failed unexpectedly', err);
    });
  }, [refresh]);

  return { counters, total, loading, error, refresh };
}
