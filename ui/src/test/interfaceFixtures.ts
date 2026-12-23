import type { InterfaceHistoryResponse } from '../types/generated/interface-history-response';
import type { InterfaceStatsResponse } from '../types/generated/interface-stats-list-response';

function iface(
  ifIndex: number,
  name: string,
  inErrorsPerSec: number | null,
): InterfaceStatsResponse {
  return {
    targetId: 'target-core',
    targetName: 'core-sw-01.example.net',
    ifIndex,
    name,
    alias: 'uplink to distribution block B',
    operStatus: inErrorsPerSec === null ? 'down' : 'up',
    speedBps: 10_000_000_000,
    ...(inErrorsPerSec === null
      ? {}
      : {
          rates: {
            sampledAt: '2026-10-07T12:00:00Z',
            inOctetsPerSec: 812_500_000,
            outOctetsPerSec: 93_750_000,
            inUtilizationPct: 65,
            outUtilizationPct: 7.5,
            inErrorsPerSec,
            outErrorsPerSec: 0,
            inDiscardsPerSec: 0.004,
            outDiscardsPerSec: 0,
          },
        }),
  };
}

/** Four interfaces whose error rates are out of order, the last with no rate yet. */
export const INTERFACES: InterfaceStatsResponse[] = [
  iface(3, 'TenGigabitEthernet1/0/3', 4.2),
  iface(1, 'TenGigabitEthernet1/0/1', 0.5),
  iface(2, 'TenGigabitEthernet1/0/2', 0),
  iface(4, 'TenGigabitEthernet1/0/4', null),
];

/** A window of four polls with one error burst; the 7-day window holds none. */
type HistoryRange = InterfaceHistoryResponse['range'];

/** The window a request's `range` query names; the daemon's default is a day. */
export function historyRange(value: string | null): HistoryRange {
  return value === '1h' || value === '7d' ? value : '24h';
}

export function interfaceHistory(range: HistoryRange): InterfaceHistoryResponse {
  const to = Date.parse('2026-10-08T12:00:00Z');
  const points = [0, 1, 2, 3].map((i) => ({
    sampledAt: new Date(to - (4 - i) * 60_000).toISOString(),
    inOctetsPerSec: 812_500_000,
    outOctetsPerSec: 93_750_000,
    inErrorsPerSec: i === 2 ? 4.2 : 0,
    outErrorsPerSec: 0,
    inDiscardsPerSec: 0,
    outDiscardsPerSec: 0,
  }));
  return {
    targetId: 'target-core',
    ifIndex: 3,
    range,
    from: new Date(to - 3_600_000).toISOString(),
    to: new Date(to).toISOString(),
    bucketSeconds: 15,
    points: range === '7d' ? [] : points,
  };
}
