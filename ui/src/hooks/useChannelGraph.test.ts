import { act, renderHook } from '@testing-library/react';
import { expect, it, vi } from 'vitest';
import { useChannelGraph } from './useChannelGraph';

const { mockGet } = vi.hoisted(() => ({
  mockGet: vi.fn<(path: string) => Promise<unknown>>(),
}));
vi.mock('../api', () => ({ api: { get: mockGet } }));

it('escapes an adapter name in the request', async () => {
  mockGet.mockResolvedValue({});
  const { result } = renderHook(() =>
    useChannelGraph({ isWifi: true, currentInterface: 'Wi-Fi #2 & lab' }),
  );
  await act(result.current.fetchChannelGraphData);
  expect(mockGet).toHaveBeenCalledWith(
    '/api/v1/wifi/wifi/channel-graph?interface=Wi-Fi%20%232%20%26%20lab',
  );
});
