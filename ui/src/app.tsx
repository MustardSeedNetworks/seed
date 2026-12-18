/**
 * Main Application Component
 *
 * Root component for Seed by Mustard Seed Networks. After the B1 refactor
 * this file is intentionally small: it owns only the pre-dashboard GATING —
 * setup wizard, loading, and login — plus session-expiration handling. The
 * gating renders inside the licence and role providers (`AppBody`).
 *
 * All authenticated runtime wiring (theme, settings, interfaces, cards, SSE,
 * polling, run-all-tests orchestration) lives in `useAppOrchestration`, and the
 * authenticated UI is rendered by `<AppShell>`. The orchestration hook is called
 * unconditionally here (regardless of auth) so hook/effect timing and global
 * side effects (theme on the login screen, logger auth toggle) are unchanged —
 * the split is purely structural.
 */

import type { JSX } from 'react';
import { lazy, Suspense, useEffect } from 'react';
import { useTranslation } from 'react-i18next';
import { setSessionExpiredCallback } from './api';
import { useAppOrchestration } from './app/useAppOrchestration';
import { StepUpDialog } from './components/auth/StepUpDialog';
import { ApiActionError } from './components/ui/ApiActionError';
import { LicenseProvider, useLicense } from './contexts/LicenseContext';
import { RoleProvider } from './contexts/RoleContext';
import { useAuth } from './hooks/useAuth';
import { useSetupState } from './hooks/useSetupState';

// Each gate outcome is its own chunk: a signed-in session never downloads the
// setup wizard or the login form, and the login screen never waits for the
// dashboard shell.
const SetupWizard = lazy(() =>
  import('./components/setup/SetupWizard').then((m) => ({ default: m.SetupWizard })),
);
const LoginForm = lazy(() => import('./app/LoginForm').then((m) => ({ default: m.LoginForm })));
const AppShell = lazy(() => import('./app/AppShell').then((m) => ({ default: m.AppShell })));

interface AppBodyProps {
  auth: ReturnType<typeof useAuth>;
  setup: ReturnType<typeof useSetupState>;
}

/** The gated content, rendered inside the providers so it can read the licence. */
function AppBody({ auth, setup }: AppBodyProps): JSX.Element {
  const { t } = useTranslation('common');
  const { isAuthenticated, login, completeSecondFactor, logout, logoutFailed, isLoading, error } =
    auth;
  const { needsSetup, setupStatus, setupUnavailable, completeSetup } = setup;

  // All authenticated runtime wiring. Called unconditionally (before any gating
  // return) so hook order is stable and effect timing matches the pre-refactor
  // god component. It runs under LicenseProvider so the event stream opens
  // only when the licence includes it: the daemon refuses it otherwise (#4149).
  const { hasFeature } = useLicense();
  const orchestration = useAppOrchestration({
    isAuthenticated,
    liveStream: hasFeature('live_telemetry'),
  });

  const loadingScreen = (
    <div className="min-h-screen flex-center">
      <div className="text-text-muted">{t('status.loading')}</div>
    </div>
  );

  // Show setup wizard if needed (before auth check)
  let content: JSX.Element;
  if (setupUnavailable) {
    // Setup is pending but the daemon could not write the setup code; its
    // answer says what to do on the host. A sign-in form would ask for an
    // account that does not exist yet.
    content = (
      <div className="min-h-screen flex-center px-4">
        <div className="w-full max-w-md">
          <ApiActionError error={setupUnavailable} data-testid="setup-unavailable" />
        </div>
      </div>
    );
  } else if (needsSetup === true) {
    content = (
      <SetupWizard
        onComplete={completeSetup}
        onLogin={login}
        {...(setupStatus ? { status: setupStatus } : {})}
      />
    );
  } else if (needsSetup === null) {
    // Show loading while checking setup status
    content = loadingScreen;
  } else if (!isAuthenticated) {
    content = (
      <LoginForm
        onLogin={login}
        onSecondFactor={completeSecondFactor}
        isLoading={isLoading}
        error={error}
      />
    );
  } else {
    content = (
      <>
        <AppShell
          orchestration={orchestration}
          logout={() => void logout()}
          logoutFailed={logoutFailed}
        />
        <StepUpDialog />
      </>
    );
  }

  return <Suspense fallback={loadingScreen}>{content}</Suspense>;
}

/**
 * Main App Component — authentication/setup gating and mount.
 */
function App(): JSX.Element {
  const auth = useAuth();
  const { isAuthenticated, expireSession } = auth;
  // Setup wizard state (extracted to hook #889)
  const setup = useSetupState();

  // Handle session expiration via API client callback.
  //
  // Calls expireSession() (clears state, sets the error banner), NOT logout():
  // a 401 that survived a refresh attempt already means the server considers
  // the session gone, so logout()'s POST /api/v1/auth/logout has nothing left
  // to invalidate. Sending it anyway was actively harmful — background
  // fetches issued before authentication settles (RoleProvider, LicenseProvider)
  // 401 on the login screen and fire this callback, and logout()'s real
  // network call could land *after* a concurrent re-login's response, its
  // Set-Cookie clearing the session the fresh login had just established
  // (seed#2407 CI flake in e2e/auth-complete.spec.ts "should allow re-login
  // after session expiry"). expireSession() only ever touches client state.
  useEffect(() => {
    setSessionExpiredCallback(() => {
      expireSession();
    });
    return (): void => {
      setSessionExpiredCallback(null);
    };
  }, [expireSession]);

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
        <AppBody auth={auth} setup={setup} />
      </RoleProvider>
    </LicenseProvider>
  );
}

export default App;
