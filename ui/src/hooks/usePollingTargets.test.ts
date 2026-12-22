import { renderHook, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { SNMPWalkResponse } from '../types/generated/snmp-walk-response';
import { usePollingTargets } from './usePollingTargets';

const { mockGet, mockPost } = vi.hoisted(() => ({
  mockGet: vi.fn<(path: string) => Promise<unknown>>(),
  mockPost: vi.fn<(path: string, body?: unknown) => Promise<unknown>>(),
}));
vi.mock('../api/client', () => ({ api: { get: mockGet, post: mockPost } }));

describe('usePollingTargets', () => {
  beforeEach(() => {
    mockGet.mockReset().mockResolvedValue({ count: 0, targets: [] });
    mockPost.mockReset();
  });

  it('walks a subtree by posting the OID or object name to the target', async () => {
    const walked: SNMPWalkResponse = {
      targetId: 't1',
      oid: '1.3.6.1.2.1.1',
      rows: [],
      truncated: false,
    };
    mockPost.mockResolvedValue(walked);
    const { result } = renderHook(() => usePollingTargets());
    await waitFor(() => expect(result.current.loading).toBe(false));

    await expect(result.current.walk('t1', 'ifDescr')).resolves.toBe(walked);

    expect(mockPost).toHaveBeenCalledExactlyOnceWith('/api/v1/polling-targets/t1/walk', {
      oid: 'ifDescr',
    });
  });
});
