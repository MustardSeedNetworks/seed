/**
 * useNeighbourCache — this device's own ARP/NDP neighbour cache (#328).
 *
 * Not to be confused with /api/v1/topology/arp, which serves SNMP-harvested
 * bindings from remote nodes. This is what the box in front of the operator can
 * see on its own link, which is what they need when an IP is not resolving to a
 * MAC on the segment they are plugged into.
 */

import { toApiError } from '@mustardseednetworks/auth-ui/errors';
import type { ActionErrorValue } from '@mustardseednetworks/ui-shared/ActionError';
import { useEffect, useState } from 'react';
import { api } from '../api';
import { LogComponents, logger } from '../lib/logger';
import type {
  NeighbourCacheResponse,
  NeighbourEntry,
} from '../types/generated/neighbour-cache-response';

interface NeighbourCache {
  entries: NeighbourEntry[];
  loading: boolean;
  error: ActionErrorValue | null;
  refresh: () => Promise<void>;
}

export function useNeighbourCache(): NeighbourCache {
  const [entries, setEntries] = useState<NeighbourEntry[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<ActionErrorValue | null>(null);

  const refresh = async (): Promise<void> => {
    setLoading(true);
    setError(null);
    await api
      .get<NeighbourCacheResponse>('/api/v1/network/neighbours')
      .then((response) => {
        setEntries(response?.entries ?? []);
      })
      .catch((err: unknown) => {
        setError(toApiError(err));
        logger.error(LogComponents.DISCOVERY, 'Failed to read the neighbour cache', err);
      });
    setLoading(false);
  };

  useEffect(() => {
    refresh().catch((err: unknown) => {
      logger.error(LogComponents.NETWORK, 'Refresh failed unexpectedly', err);
    });
  }, [refresh]);

  return { entries, loading, error, refresh };
}
