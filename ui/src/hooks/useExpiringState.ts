import { useEffect, useState } from 'react';
import type { SaveStatus } from '../types/settings';

/**
 * State that returns to `resting` by itself, for notices such as "Copied".
 * Every set starts the wait again, and unmounting cancels it. `expires` limits
 * which values are temporary; without it, every value but `resting` is.
 */
export function useExpiringState<T>(
  resting: T,
  ms: number,
  expires?: (value: T) => boolean,
): [T, (value: T) => void] {
  // Boxed, so setting the value it already has still restarts the wait.
  const [held, setHeld] = useState({ value: resting });
  const temporary = expires ? expires(held.value) : held.value !== resting;

  useEffect(() => {
    if (!temporary) {
      return;
    }
    const timer = setTimeout(() => setHeld({ value: resting }), ms);
    return (): void => clearTimeout(timer);
  }, [held, temporary, resting, ms]);

  return [held.value, (value) => setHeld({ value })];
}

const isSaved = (status: SaveStatus): boolean => status === 'saved';

/** A save's status; "saved" gives way to idle after two seconds. */
export function useSaveStatus(): [SaveStatus, (status: SaveStatus) => void] {
  return useExpiringState<SaveStatus>('idle', 2000, isSaved);
}
