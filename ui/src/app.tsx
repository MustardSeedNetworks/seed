/**
 * Main Application Component
 *
 * Root component for Seed by Mustard Seed Networks. It owns only what stands in
 * front of the dashboard: the auth gate (first-run setup, sign-in, recovery)
 * and what happens when the session ends. The gate renders inside the licence
 * and role providers (`AppBody`).
 *
 * All authenticated runtime wiring (theme, settings, interfaces, cards, SSE,
 * polling, run-all-tests orchestration) lives in `useAppOrchestration`, and the
 * authenticated UI is rendered by `<AppShell>`. The orchestration hook is called
 * unconditionally here, so the theme and the logger's auth toggle also work on
 * the sign-in page.
 */

import type { JSX } from 'react';
import { lazy, useEffect, useState } from 'react';
import { setSessionExpiredCallback } from './api';
import { useAppOrchestration } from './app/useAppOrchestration';
import { SignInGate } from './components/auth/SignInGate';
import { LicenseProvider, useLicense } from './contexts/LicenseContext';
import { RoleProvider } from './contexts/RoleContext';
import { useAuthStore } from './stores/authStore';

const AppShell = lazy(() => import('./app/AppShell').then((m) => ({ default: m.AppShell })));
const StepUpDialog = lazy(() =>
  import('./components/auth/StepUpDialog').then((m) => ({ default: m.StepUpDialog })),
);

/** The gated content, rendered inside the providers so it can read the licence. */
function AppBody({ isAuthenticated }: { isAuthenticated: boolean }): JSX.Element {
  const logout = useAuthStore((s) => s.logout);
  const [logoutFailed, setLogoutFailed] = useState(false);

  // It runs under LicenseProvider so the event stream opens only when the
  // licence includes it: the daemon refuses it otherwise (#4149).
  const { hasFeature } = useLicense();
  const orchestration = useAppOrchestration({
    isAuthenticated,
    liveStream: hasFeature('live_telemetry'),
  });

  const signOut = async (): Promise<void> => {
    setLogoutFailed(!(await logout()));
  };

  return (
    <SignInGate>
      <AppShell
        orchestration={orchestration}
        logout={() => void signOut()}
        logoutFailed={logoutFailed}
      />
      <StepUpDialog />
    </SignInGate>
  );
}

function App(): JSX.Element {
  const isAuthenticated = useAuthStore((s) => s.isAuthenticated);

  // A 401 that survived a refresh means the server already considers the
  // session gone, so this only clears the browser's side. A sign-out request
  // here once landed after a concurrent sign-in and cleared the cookies it had
  // just set (seed#2407).
  useEffect(() => {
    setSessionExpiredCallback(() => useAuthStore.getState().expireSession());
    return (): void => setSessionExpiredCallback(null);
  }, []);

  // RoleProvider/LicenseProvider live here — not in main.tsx wrapping <App>
  // from the outside — because only App knows `isAuthenticated`. Gating
  // their fetches on it stops GET /api/v1/users/me and GET /api/v1/license
  // from ever firing while unauthenticated (the setup wizard, the loading
  // screen, and the login form all render above); previously both fetched
  // unconditionally on mount, 401ing on the login screen and — via the API
  // client's automatic refresh-then-session-expired handling — firing real
  // logout traffic that could race a concurrent real login (seed#2422).
  return (
    <LicenseProvider isAuthenticated={isAuthenticated}>
      <RoleProvider isAuthenticated={isAuthenticated}>
        <AppBody isAuthenticated={isAuthenticated} />
      </RoleProvider>
    </LicenseProvider>
  );
}

export default App;
