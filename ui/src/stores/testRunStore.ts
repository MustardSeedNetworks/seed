/**
 * Test-run orchestration store (Zustand).
 *
 * Replaces the former `window` CustomEvent bus that coordinated the
 * "Run All Tests" flow (`runAllTests` → `cardTestComplete` → `testsComplete`).
 * The event bus was global, untyped, and untestable, and its completion
 * accounting raced the listener lifecycle — the root cause behind the C2
 * false-`testsComplete` defect (seed#1568). This store makes the run a small,
 * typed, unit-testable state machine.
 *
 * Flow:
 *   1. A trigger (FAB click, link-up auto-run) calls `start()`. This bumps
 *      `startSignal` (subscribers react and kick off their work) and `runId`
 *      (scopes async backstops to a single run).
 *   2. The orchestrator (app shell) declares which card-managed tests the run
 *      must await via `awaitTests(...)`. An empty set completes the run at once.
 *   3. Each card calls `reportComplete(test)` when its test settles, or at once
 *      for one it cannot run. The last expected report flips the run back to
 *      `idle`. A report can come before step 2, and counts.
 *   4. A backstop timeout calls `settlePartial(runId)`; a run that did not see
 *      every report is surfaced as `partial`, never as a silent `idle` (the C2
 *      correctness invariant).
 *
 * The app shell subscribes with {@link useTestRunSignal}, a card runs its test
 * with {@link useCardTestRun}; read `status` for UI (e.g. the FAB) directly.
 *
 * Related: seed#1568 (C2), SEED_UI_ARCH_PLAN.md A2/H2.
 */

import { useEffect, useRef } from 'react';
import { create } from 'zustand';
import { devtools, subscribeWithSelector } from 'zustand/middleware';

export type TestRunStatus = 'idle' | 'running' | 'partial';

interface TestRunState {
  /** Current run lifecycle state. `partial` persists until the next `start()`. */
  status: TestRunStatus;
  /** Monotonic counter bumped on every `start()`; subscribers react to changes. */
  startSignal: number;
  /** Monotonic run identifier; backstops capture it to ignore stale timeouts. */
  runId: number;
  /** Card-managed tests still awaited for the active run. */
  pending: string[];
  /** Full set of card-managed tests for the active run (for "X of Y" messaging). */
  expected: string[];
  /** True once `awaitTests` has declared the set. */
  awaiting: boolean;
  /** Tests that reported before `awaitTests` declared the set. */
  reported: string[];
  /** Tests a card has taken on in this run, so each starts once. */
  claimed: string[];
}

interface TestRunActions {
  /** Begin a run: clear prior outcome, bump the start signal and run id. Returns the new run id. */
  start: () => number;
  /** Declare the card-managed tests to await; an empty set completes at once. */
  awaitTests: (tests: string[]) => void;
  /** Take on a test for the active run. False when there is none, or it is taken. */
  claim: (test: string) => boolean;
  /** Record a card-managed test as finished; the last one settles the run. */
  reportComplete: (test: string) => void;
  /** Backstop: mark the still-running run (matched by id) as partial. */
  settlePartial: (runId: number) => void;
  /** Reset to the initial idle state (used by tests and on teardown). */
  reset: () => void;
}

const initialState: TestRunState = {
  status: 'idle',
  startSignal: 0,
  runId: 0,
  pending: [],
  expected: [],
  awaiting: false,
  reported: [],
  claimed: [],
};

// NB: the store type is inferred (not annotated) so the `subscribeWithSelector`
// augmentation to `.subscribe(selector, listener)` survives — an explicit
// `UseBoundStore<StoreApi<…>>` annotation would erase that overload, which
// `useTestRunSignal` below depends on.
export const useTestRunStore = create<TestRunState & TestRunActions>()(
  devtools(
    subscribeWithSelector((set, get) => ({
      ...initialState,

      start: (): number => {
        set(
          (s) => ({
            status: 'running',
            startSignal: s.startSignal + 1,
            runId: s.runId + 1,
            pending: [],
            expected: [],
            awaiting: false,
            reported: [],
            claimed: [],
          }),
          false,
          'testRun/start',
        );
        return get().runId;
      },

      awaitTests: (tests: string[]) =>
        set(
          (s) => {
            if (s.status !== 'running') {
              return {};
            }
            const pending = tests.filter((test) => !s.reported.includes(test));
            if (pending.length === 0) {
              // Nothing left to wait for — a genuine, complete run.
              return { status: 'idle', pending, expected: tests, awaiting: false };
            }
            return { expected: tests, pending, awaiting: true };
          },
          false,
          'testRun/awaitTests',
        ),

      claim: (test: string): boolean => {
        const { status, claimed } = get();
        if (status !== 'running' || claimed.includes(test)) {
          return false;
        }
        set({ claimed: [...claimed, test] }, false, 'testRun/claim');
        return true;
      },

      reportComplete: (test: string) =>
        set(
          (s) => {
            if (s.status !== 'running') {
              return {};
            }
            if (!s.awaiting) {
              return { reported: [...s.reported, test] };
            }
            if (!s.pending.includes(test)) {
              return {};
            }
            const pending = s.pending.filter((t) => t !== test);
            if (pending.length === 0) {
              // Every awaited card reported — a genuine, complete run.
              return { status: 'idle', pending: [], awaiting: false };
            }
            return { pending };
          },
          false,
          'testRun/reportComplete',
        ),

      settlePartial: (runId: number) =>
        set(
          (s) => {
            if (s.status !== 'running' || s.runId !== runId) {
              return {};
            }
            return { status: 'partial', awaiting: false };
          },
          false,
          'testRun/settlePartial',
        ),

      reset: () => set({ ...initialState }, false, 'testRun/reset'),
    })),
    { name: 'testRunStore' },
  ),
);

/**
 * Subscribe to run starts. `handler` is invoked once per `start()` with the
 * run's id, using the latest closure each render — replicating the
 * fire-once-per-event semantics of the former `window` `runAllTests` listener
 * without re-firing when unrelated dependencies change.
 */
export function useTestRunSignal(handler: (runId: number) => void): void {
  const handlerRef = useRef(handler);
  handlerRef.current = handler;

  useEffect(
    () =>
      useTestRunStore.subscribe(
        (s) => s.startSignal,
        (signal, previous) => {
          if (signal !== previous) {
            handlerRef.current(useTestRunStore.getState().runId);
          }
        },
      ),
    [],
  );
}

/**
 * Run a card's test once in each run. Pages load on demand, so a card can
 * appear while a run is under way: it joins that run. `ready` holds the test
 * back until the card knows whether it can run it.
 */
export function useCardTestRun(test: string, ready: boolean, run: () => void): void {
  const activeRun = useTestRunStore((s) => (s.status === 'running' ? s.runId : null));
  const runRef = useRef(run);
  runRef.current = run;

  useEffect(() => {
    if (activeRun !== null && ready && useTestRunStore.getState().claim(test)) {
      runRef.current();
    }
  }, [activeRun, ready, test]);
}
