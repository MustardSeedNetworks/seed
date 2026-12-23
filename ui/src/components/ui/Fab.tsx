import { Button } from '@mustardseednetworks/ui-shared/Button';
import { Tooltip } from '@mustardseednetworks/ui-shared/Tooltip';
/**
 * Floating Action Button (FAB) Component
 *
 * Fixed-position button in the bottom-right corner for triggering quick actions.
 *
 * Features:
 * - Fixed positioning (bottom-right corner)
 * - Loading spinner animation while tests are running
 * - Starts a run via the testRunStore (`start()`)
 * - Fallback 60-second backstop if the run never settles
 * - Disabled state during test execution
 * - Keyboard accessible with focus ring
 * - Touch-friendly sizing (56x56 pixels)
 *
 * Run state (idle / running / partial) is owned by the testRunStore, not by
 * local component state or a `window` event bus — see seed#1568 (C2) and the
 * store's module doc. The FAB reads `status` and triggers `start()`.
 *
 * The FAB is rendered at the root App level and provides quick access
 * to running all network diagnostics without opening settings.
 */

import type React from 'react';
import { useEffect, useRef } from 'react';
import { useTranslation } from 'react-i18next';
import { useTestRunStore } from '../../stores/testRunStore';
import { cn, icon as iconTokens, layout, radius } from '../../styles/theme';

/**
 * Props for FAB component
 */
interface FabProps {
  /** Additional CSS classes */
  className?: string;
  /**
   * `floating` is the circular fixed-layer control. `inline` is the same
   * action as a labelled button for the page header, used at phone width
   * where the fixed layer has nowhere to sit: on `/link` the status band
   * occupies y 544-827 of an 844px viewport, so a bottom-right FAB covers the
   * Speed/Duplex/MTU figures whatever its offset (#2646). It also gives the
   * control a label a touch user can read, which a hover tooltip cannot.
   */
  variant?: 'floating' | 'inline';
}

/**
 * Floating Action Button - triggers all diagnostic tests
 */
export function Fab({ className = '', variant = 'floating' }: FabProps): React.JSX.Element {
  // Run state is owned by the store. `running` disables the button and shows the
  // spinner; `partial` warns that the previous run finished without every check
  // reporting — surfaced distinctly so partial results are never presented as a
  // clean completion (the C2 correctness fix, seed#1568).
  const { t } = useTranslation('common');
  const status = useTestRunStore((s) => s.status);
  const start = useTestRunStore((s) => s.start);
  const isRunning = status === 'running';
  const partial = status === 'partial';
  const timeoutRef = useRef<ReturnType<typeof setTimeout> | null>(null);

  // Clear a pending backstop on unmount.
  useEffect(
    () => (): void => {
      if (timeoutRef.current) {
        clearTimeout(timeoutRef.current);
      }
    },
    [],
  );

  const handleClick = (): void => {
    if (isRunning) {
      return;
    }
    const runId = start();

    if (timeoutRef.current) {
      clearTimeout(timeoutRef.current);
    }
    // Backstop: if the run never settles (e.g. the orchestrator never ran),
    // mark it partial — never silently "done". Scoped to this run id so a
    // stale timeout cannot clobber a later run.
    timeoutRef.current = setTimeout(() => {
      useTestRunStore.getState().settlePartial(runId);
    }, 60000);
  };

  const runStatus = isRunning ? 'running' : partial ? 'partial' : 'idle';
  const label = partial ? t('buttons.runAllTestsPartial') : t('buttons.runAllTests');

  const iconSize = variant === 'inline' ? iconTokens.size.sm : iconTokens.size.lg;
  const icon = isRunning ? (
    <svg
      className={cn(iconSize, 'animate-spin')}
      fill="none"
      viewBox="0 0 24 24"
      aria-hidden="true"
    >
      <circle className="stroke-current/25" cx="12" cy="12" r="10" strokeWidth="4" />
      <path
        className="fill-current/75"
        d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4zm2 5.291A7.962 7.962 0 014 12H0c0 3.042 1.135 5.824 3 7.938l3-2.647z"
      />
    </svg>
  ) : partial ? (
    // Partial run: a warning triangle distinguishes "some checks did not
    // finish" from a clean completion, so partial results are never read as
    // final (C2). A re-click clears it and starts a fresh run.
    <svg
      className={iconSize}
      fill="none"
      stroke="currentColor"
      strokeWidth="2"
      strokeLinecap="round"
      strokeLinejoin="round"
      viewBox="0 0 24 24"
      aria-hidden="true"
    >
      <path d="M10.29 3.86 1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0Z" />
      <path d="M12 9v4" />
      <path d="M12 17h.01" />
    </svg>
  ) : (
    <svg className={iconSize} fill="currentColor" viewBox="0 0 24 24" aria-hidden="true">
      <path d="M8 5v14l11-7z" />
    </svg>
  );
  // aria-busy + data-testid let E2E specs synchronise on the "running" → "idle"
  // transition without racing the animate-spin class on the SVG. See seed#1168 /
  // E2E_CONVENTIONS. data-run-status additionally exposes the partial outcome
  // (idle | running | partial).
  const runProps = {
    onClick: handleClick,
    disabled: isRunning,
    'aria-label': label,
    'aria-busy': isRunning,
    'data-testid': 'fab-run-all-tests',
    'data-running': isRunning ? 'true' : 'false',
    'data-run-status': runStatus,
  };

  return (
    <Tooltip text={label}>
      {variant === 'inline' ? (
        <Button variant="primary" icon={icon} className={className} {...runProps}>
          {t('buttons.runAllTests')}
        </Button>
      ) : (
        // raw-control: 56px circular floating action, a size and shape Button does not have
        <button
          type="button"
          {...runProps}
          data-control-scale-exempt=""
          className={cn(
            'bg-brand-primary text-on-brand shadow-lg hover:bg-brand-accent active:scale-95 transition-all touch-manipulation focus:outline-none focus:ring-4 focus:ring-brand-primary/50 focus:ring-offset-2 focus:ring-offset-surface-base w-14 h-14',
            layout.flex.center,
            radius.full,
            isRunning && 'opacity-75 cursor-not-allowed',
            className,
          )}
        >
          {icon}
        </button>
      )}
    </Tooltip>
  );
}
