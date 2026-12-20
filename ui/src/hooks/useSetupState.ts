/**
 * Setup State Hook
 *
 * Whether first-run setup is pending, read once on mount: the gate in front
 * of sign-in. The setup page reads the status again itself and shows its
 * details, so only the answer to "pending?" lives here. A status the daemon
 * refuses (the 503 of an install that could not write its setup code) counts
 * as pending, so the setup page shows the reason and Retry instead of a
 * sign-in form for an account that does not exist yet.
 *
 * Extracted from App.tsx to reduce component complexity (#889).
 */

import { toApiError } from '@mustardseednetworks/auth-ui/errors';
import { useEffect, useState } from 'react';
import { fetchSetupStatus } from '../components/setup/setupApi';
import { LogComponents, logger } from '../lib/logger';

interface UseSetupStateReturn {
  /** Whether the system needs initial setup (null = loading) */
  needsSetup: boolean | null;
  /** Mark setup as complete (clears setup state) */
  completeSetup: () => void;
}

/** Where an installer's first-run link (roots setupcode.Link) lands. */
const SETUP_PATH = '/setup';

/**
 * The app has no /setup page of its own: once setup is over, a first-run
 * link that is opened again or was never used goes to the dashboard rather
 * than Not Found.
 */
function leaveSetupPath(): void {
  if (window.location.pathname === SETUP_PATH) {
    window.history.replaceState(window.history.state, '', '/');
  }
}

async function setupPending(): Promise<boolean> {
  try {
    return (await fetchSetupStatus()).needsSetup;
  } catch (err) {
    const error = toApiError(err);
    if (error.status === 503) {
      return true;
    }
    // Unreachable or malformed: assume setup is complete, and let the
    // sign-in form report what it finds.
    logger.warn(LogComponents.SETUP, 'Setup status unreadable', {
      code: error.code,
      status: error.status,
    });
    return false;
  }
}

/**
 * Hook for managing setup wizard state.
 * Automatically checks setup status on mount.
 */
export function useSetupState(): UseSetupStateReturn {
  const [needsSetup, setNeedsSetup] = useState<boolean | null>(null);

  useEffect(() => {
    let live = true;
    void setupPending().then((pending) => {
      if (!live) {
        return;
      }
      if (!pending) {
        leaveSetupPath();
      }
      setNeedsSetup(pending);
    });
    return (): void => {
      live = false;
    };
  }, []);

  const completeSetup = (): void => {
    leaveSetupPath();
    setNeedsSetup(false);
  };

  return { needsSetup, completeSetup };
}

export default useSetupState;
