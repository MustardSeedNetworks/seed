/**
 * Application Entry Point
 *
 * Initializes the Seed React application with:
 * - React StrictMode for development warnings
 * - Global error boundary for crash protection
 * - React Query for API state management (#890)
 * - Profile context provider for all configuration (profiles own all settings)
 * - Root App component
 *
 * The application is mounted to the DOM element with id="root"
 * defined in index.html.
 */

import '@fontsource-variable/manrope';
import '@fontsource-variable/inter';
import '@fontsource-variable/jetbrains-mono';
import { QueryClientProvider } from '@tanstack/react-query';
import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import App from './app';
import { StepUpReturn } from './components/auth/StepUpReturn';
import { ErrorBoundary } from './components/ErrorBoundary';
import { ProfileProvider } from './contexts/profileContext';
import { initThemeFromStorage } from './hooks/useTheme';
import { i18nReady } from './i18n';
import { getQueryClient } from './lib/queryClient';
import './index.css';

// Before the first paint and before the awaited i18n load below, which would
// otherwise leave the page unthemed while locale files arrive.
initThemeFromStorage();

// Mount the React application to the root DOM element
// QueryClientProvider enables React Query for API caching and deduplication
// ProfileProvider now manages both profiles AND all user settings
//
// LicenseProvider/RoleProvider are NOT wired here: they live inside <App>
// itself now, gated on `isAuthenticated` (seed#2422 follow-up). Only App
// knows that value, and gating on it is what stops GET /api/v1/users/me
// and GET /api/v1/license from firing before the user is authenticated.
const rootElement: HTMLElement | null = document.getElementById('root');
if (!rootElement) {
  throw new Error('Root element not found');
}
await i18nReady;
// The identity provider returns a step-up's sign-in window here; it shows the
// outcome and closes instead of loading the app (StepUpReturn).
const stepUpOutcome = new URLSearchParams(window.location.search).get('sso_step_up');
createRoot(rootElement).render(
  <StrictMode>
    <ErrorBoundary>
      {stepUpOutcome === null ? (
        <QueryClientProvider client={getQueryClient()}>
          <ProfileProvider>
            <App />
          </ProfileProvider>
        </QueryClientProvider>
      ) : (
        <StepUpReturn confirmed={stepUpOutcome === 'done'} />
      )}
    </ErrorBoundary>
  </StrictMode>,
);
