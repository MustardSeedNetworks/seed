import { act, renderHook } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { useExpiringState, useSaveStatus } from './useExpiringState';

beforeEach(() => {
  vi.useFakeTimers();
});
afterEach(() => {
  vi.useRealTimers();
});

function wait(ms: number): void {
  act(() => {
    vi.advanceTimersByTime(ms);
  });
}

describe('useSaveStatus', () => {
  it('shows saved for two seconds, and keeps every other status', () => {
    const { result } = renderHook(() => useSaveStatus());
    act(() => result.current[1]('saved'));
    wait(1999);
    expect(result.current[0]).toBe('saved');
    wait(1);
    expect(result.current[0]).toBe('idle');

    act(() => result.current[1]('error'));
    wait(60_000);
    expect(result.current[0]).toBe('error');
  });

  it("does not let an earlier save's wait end a later save", () => {
    const { result } = renderHook(() => useSaveStatus());
    act(() => result.current[1]('saved'));
    wait(1500);
    act(() => result.current[1]('saving'));
    wait(1000);
    expect(result.current[0]).toBe('saving');
    act(() => result.current[1]('saved'));
    wait(1999);
    expect(result.current[0]).toBe('saved');
  });

  it('leaves no timer behind when it unmounts (#4376)', () => {
    const { result, unmount } = renderHook(() => useSaveStatus());
    act(() => result.current[1]('saved'));
    expect(vi.getTimerCount()).toBe(1);
    unmount();
    expect(vi.getTimerCount()).toBe(0);
  });
});

describe('useExpiringState', () => {
  it('starts the wait again when the same value is set again', () => {
    const { result } = renderHook(() => useExpiringState(false, 2000));
    act(() => result.current[1](true));
    wait(1500);
    act(() => result.current[1](true));
    wait(1500);
    expect(result.current[0]).toBe(true);
    wait(500);
    expect(result.current[0]).toBe(false);
  });
});
