/**
 * Setup State Hook
 *
 * Manages state for the initial setup wizard flow: whether setup is pending
 * and, while it is, the setup status the wizard shows (the default admin
 * name, the host step that reads the setup code, and when the code expires).
 *
 * Extracted from App.tsx to reduce component complexity (#889).
 */

import type { ApiError } from '@mustardseednetworks/auth-ui/errors';
import type { SetupStatus } from '@mustardseednetworks/auth-ui/firstrun';
import { useEffect, useState } from 'react';
import { checkSetupStatus } from '../components/setup/setupApi';
import { LogComponents, logger } from '../lib/logger';

interface UseSetupStateReturn {
  /** Whether the system needs initial setup (null = loading) */
  needsSetup: boolean | null;
  /** The status served while setup is pending */
  setupStatus: SetupStatus | undefined;
  /** Why pending setup cannot be offered (setup/status answered 503) */
  setupUnavailable: ApiError | undefined;
  /** Mark setup as complete (clears setup state) */
  completeSetup: () => void;
}

/**
 * Hook for managing setup wizard state.
 * Automatically checks setup status on mount.
 *
 * @returns Object with setup state and completion handler
 */
export function useSetupState(): UseSetupStateReturn {
  const [needsSetup, setNeedsSetup] = useState<boolean | null>(null);
  const [setupStatus, setSetupStatus] = useState<SetupStatus | undefined>(undefined);
  const [setupUnavailable, setSetupUnavailable] = useState<ApiError | undefined>(undefined);

  // Check if setup is needed on mount
  useEffect(() => {
    checkSetupStatus()
      .then((check) => {
        if ('unavailable' in check) {
          setNeedsSetup(true);
          setSetupUnavailable(check.unavailable);
          return;
        }
        setNeedsSetup(check.status.needsSetup);
        if (check.status.needsSetup) {
          setSetupStatus(check.status);
        }
      })
      .catch((err: unknown) => {
        // checkSetupStatus handles its own failures; reaching here is a bug in
        // the state updates above, and needsSetup stays null.
        logger.error(LogComponents.SETUP, 'Setup status handling failed', err);
      });
  }, []);

  const completeSetup = (): void => {
    setNeedsSetup(false);
    setSetupStatus(undefined);
  };

  return { needsSetup, setupStatus, setupUnavailable, completeSetup };
}

export default useSetupState;
