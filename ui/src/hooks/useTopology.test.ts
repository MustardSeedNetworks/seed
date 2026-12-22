import { renderHook, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { useTopologyNodes } from './useTopology';

const { mockGet } = vi.hoisted(() => ({
  mockGet: vi.fn<(path: string) => Promise<unknown>>(),
}));
vi.mock('../api/client', () => ({ api: { get: mockGet } }));

describe('useTopologyNodes', () => {
  beforeEach(() => {
    mockGet.mockReset().mockResolvedValue({ count: 0, nodes: [] });
  });

  it('asks for more than the handler default of 200, so a large network is not cut short', async () => {
    const { result } = renderHook(() => useTopologyNodes());
    await waitFor(() => expect(result.current.loading).toBe(false));

    const path = mockGet.mock.calls[0]?.[0] ?? '';
    const limit = Number(new URL(path, 'http://seed.invalid').searchParams.get('limit'));
    expect(limit).toBeGreaterThan(200);
  });
});
