/**
 * Setup State Hook
 *
 * Manages state for the initial setup wizard flow including
 * setup status, suggested password, and the host step that reads the setup
 * code.
 *
 * Extracted from App.tsx to reduce component complexity (#889).
 */

import { type HostStep, isHostStep } from '@mustardseednetworks/auth-ui/hoststep';
import { useEffect, useState } from 'react';
import { checkSetupStatus } from '../components/setup/setupApi';
import { LogComponents, logger } from '../lib/logger';

interface UseSetupStateReturn {
  /** Whether the system needs initial setup (null = loading) */
  needsSetup: boolean | null;
  /** Suggested password from the backend (shown to user during setup) */
  suggestedPassword: string | undefined;
  /** Username from config (fixes #768) */
  setupUsername: string | undefined;
  /** The command an administrator runs on the host to read the setup code */
  setupCodeStep: HostStep | undefined;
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
  const [suggestedPassword, setSuggestedPassword] = useState<string | undefined>(undefined);
  const [setupUsername, setSetupUsername] = useState<string | undefined>(undefined);
  const [setupCodeStep, setSetupCodeStep] = useState<HostStep | undefined>(undefined);

  // Check if setup is needed on mount
  useEffect(() => {
    checkSetupStatus()
      .then((status) => {
        setNeedsSetup(status.needsSetup);
        if (status.suggestedPassword) {
          setSuggestedPassword(status.suggestedPassword);
        }
        if (status.username) {
          setSetupUsername(status.username);
        }
        if (isHostStep(status.setupCodeStep)) {
          setSetupCodeStep(status.setupCodeStep);
        }
      })
      .catch((err: unknown) => {
        // checkSetupStatus handles its own failures; reaching here is a bug in
        // the state updates above, and needsSetup stays null.
        logger.error(LogComponents.SETUP, 'Setup status handling failed', err);
      });
  }, []);

  // Mark setup as complete
  const completeSetup = (): void => {
    setNeedsSetup(false);
    setSuggestedPassword(undefined);
    setSetupCodeStep(undefined);
  };

  return {
    needsSetup,
    suggestedPassword,
    setupUsername,
    setupCodeStep,
    completeSetup,
  };
}

export default useSetupState;
