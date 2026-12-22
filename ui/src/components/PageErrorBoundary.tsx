import { Alert } from '@mustardseednetworks/ui-shared/Alert';
import { Button } from '@mustardseednetworks/ui-shared/Button';
import {
  type ErrorFallbackProps,
  ErrorBoundary as SharedErrorBoundary,
} from '@mustardseednetworks/ui-shared/ErrorBoundary';
import { PageLoadError } from '@mustardseednetworks/ui-shared/lazyPage';
import type { ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { logRenderError } from './ErrorBoundary';

function UpdatedNotice({ reload }: { reload: () => void }) {
  const { t } = useTranslation('common');
  return (
    <Alert
      tone="warning"
      title={t('errorBoundary.updatedTitle')}
      action={
        <Button size="sm" onClick={reload} data-testid="page-load-reload">
          {t('errorBoundary.reload')}
        </Button>
      }
      data-testid="page-load-error"
    >
      {t('errorBoundary.updatedMessage')}
    </Alert>
  );
}

/**
 * One page's boundary, so an error leaves the rail and the rest of the app
 * working. Key it by path: an error then stays on its page. A page whose code
 * will not load, even after lazyPage's reload, belongs to a build that is gone.
 *
 * Apart from ErrorBoundary, which every first page load downloads.
 */
export function PageErrorBoundary({ children }: { children: ReactNode }) {
  const { t } = useTranslation('common');
  return (
    <SharedErrorBoundary
      variant="page"
      labels={{
        title: t('errorBoundary.pageTitle'),
        description: t('errorBoundary.defaultMessage'),
        reload: t('errorBoundary.reload'),
        retry: t('buttons.retry'),
      }}
      onError={logRenderError}
      fallback={({ error, reload }: ErrorFallbackProps) =>
        error instanceof PageLoadError ? <UpdatedNotice reload={reload} /> : null
      }
      showDetails={import.meta.env.DEV}
    >
      {children}
    </SharedErrorBoundary>
  );
}
