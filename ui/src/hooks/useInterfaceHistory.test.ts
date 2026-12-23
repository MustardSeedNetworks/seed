import { renderHook, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { HistoryRange } from '../components/ui/TrendChart';
import { historyRange, interfaceHistory } from '../test/interfaceFixtures';
import { useInterfaceHistory } from './useInterfaceHistory';

const get = vi.hoisted(() => vi.fn<(url: string) => Promise<unknown>>());
vi.mock('../api/client', () => ({ api: { get } }));

function requested(): string[] {
  return get.mock.calls.map(([url]) => {
    const query = new URL(url, 'https://seed.test').searchParams;
    return `${query.get('target')}/${query.get('ifIndex')}/${query.get('range')}`;
  });
}

describe('useInterfaceHistory', () => {
  beforeEach(() => {
    get.mockReset();
    get.mockImplementation((url) =>
      Promise.resolve(
        interfaceHistory(historyRange(new URL(url, 'https://seed.test').searchParams.get('range'))),
      ),
    );
  });

  it('asks for the interface by target, index and window', async () => {
    const { result } = renderHook(() => useInterfaceHistory('target-core', 3, '24h'));

    await waitFor(() => expect(result.current.loading).toBe(false));
    expect(get.mock.calls[0]?.[0]).toMatch(/^\/api\/v1\/topology\/interfaces\/history\?/);
    expect(requested()).toEqual(['target-core/3/24h']);
    expect(result.current.history?.points).toHaveLength(4);
  });

  it('reads again when the window changes and shows an empty window as no points', async () => {
    const { result, rerender } = renderHook(
      ({ range }) => useInterfaceHistory('target-core', 3, range),
      { initialProps: { range: '24h' as HistoryRange } },
    );
    await waitFor(() => expect(result.current.loading).toBe(false));

    rerender({ range: '7d' });

    await waitFor(() => expect(requested()).toEqual(['target-core/3/24h', 'target-core/3/7d']));
    await waitFor(() => expect(result.current.history?.points).toEqual([]));
  });
});
