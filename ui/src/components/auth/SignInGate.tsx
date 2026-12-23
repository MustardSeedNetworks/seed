/**
 * The auth gate in front of the app (auth-ui `signin`): first-run setup, the
 * signed-out screens, or the app once the gate's probe finds a session. Setup
 * and the signed-out screens are their own chunks, so a signed-in session
 * never downloads them.
 */

import { AuthGate, useAuthGate } from '@mustardseednetworks/auth-ui/signin';
import { PageLoader } from '@mustardseednetworks/ui-shared/PageLoader';
import { type JSX, lazy, type ReactNode, Suspense, useEffect, useMemo } from 'react';
import { useTranslation } from 'react-i18next';
import { useAuthStore } from '../../stores/authStore';
import { createAuthGateAdapter } from './gateAdapter';

const SetupPage = lazy(() => import('../setup/SetupPage').then((m) => ({ default: m.SetupPage })));
const SignedOut = lazy(() => import('./SignedOut').then((m) => ({ default: m.SignedOut })));

/** Sends the gate back to its probe when the app loses its session or signs out. */
function SessionWatch(): null {
  const { recheck } = useAuthGate();
  const isAuthenticated = useAuthStore((s) => s.isAuthenticated);
  useEffect(() => {
    if (!isAuthenticated) {
      recheck();
    }
  }, [isAuthenticated, recheck]);
  return null;
}

export function SignInGate({ children }: { children: ReactNode }): JSX.Element {
  const { t } = useTranslation(['security']);
  const adapter = useMemo(() => createAuthGateAdapter(t), [t]);
  const loader = <PageLoader label={t('security:gate.checking')} />;
  return (
    <AuthGate
      adapter={adapter}
      renderSetup={(recheck) => (
        <Suspense fallback={loader}>
          <SetupPage onDone={recheck} />
        </Suspense>
      )}
      renderSignedOut={(view, navigation) => (
        <Suspense fallback={loader}>
          <SignedOut view={view} navigation={navigation} />
        </Suspense>
      )}
    >
      <SessionWatch />
      <Suspense fallback={loader}>{children}</Suspense>
    </AuthGate>
  );
}
