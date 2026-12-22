/**
 * The app-level render-error boundary around everything in main.tsx: the
 * shared boundary with seed's copy and logger. A render error anywhere below
 * lands on its fallback rather than on a white screen. The error message is
 * shown in development builds only, as it can name internals.
 */
import { ErrorBoundary as SharedErrorBoundary } from '@mustardseednetworks/ui-shared/ErrorBoundary';
import type { ErrorInfo, ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { LogComponents, logger } from '../lib/logger';

export function logRenderError(error: Error, info: ErrorInfo): void {
  logger.error(LogComponents.APP, 'ErrorBoundary caught an error', error, {
    componentStack: info.componentStack,
  });
}

export function ErrorBoundary({ children }: { children: ReactNode }) {
  const { t } = useTranslation('common');
  return (
    <SharedErrorBoundary
      labels={{
        title: t('errorBoundary.title'),
        description: t('errorBoundary.defaultMessage'),
        reload: t('errorBoundary.reload'),
      }}
      onError={logRenderError}
      showDetails={import.meta.env.DEV}
    >
      {children}
    </SharedErrorBoundary>
  );
}
