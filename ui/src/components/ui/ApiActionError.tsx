/**
 * ApiActionError: the shared ActionError with seed's translated labels, for a
 * failed primary action (save, scan, run, sign in). Pair it with
 * `useApiActionError`, which normalises what was thrown through roots'
 * `toApiError`, so the operator reads the server's message and next step and
 * can copy the request ID the service log holds the cause under.
 */
import { toApiError } from '@mustardseednetworks/auth-ui/errors';
import { ActionError, type ActionErrorValue } from '@mustardseednetworks/ui-shared/ActionError';
import { type UseActionError, useActionError } from '@mustardseednetworks/ui-shared/useActionError';
import { useTranslation } from 'react-i18next';

interface ApiActionErrorProps {
  error: ActionErrorValue | null;
  onRetry?: () => void;
  className?: string;
  'data-testid'?: string;
}

export function ApiActionError({
  error,
  onRetry,
  className,
  'data-testid': testId,
}: ApiActionErrorProps) {
  const { t } = useTranslation('common');
  const labels = {
    hintLabel: t('actionError.nextStep'),
    requestIdLabel: t('actionError.requestId'),
    copyLabel: t('actionError.copy'),
    copiedLabel: t('actionError.copied'),
    copyFailedLabel: t('copyButton.failed'),
    ...(className === undefined ? {} : { className }),
    ...(testId === undefined ? {} : { 'data-testid': testId }),
  };
  return onRetry ? (
    <ActionError error={error} {...labels} onRetry={onRetry} retryLabel={t('actionError.retry')} />
  ) : (
    <ActionError error={error} {...labels} />
  );
}

/** The error state for one action, normalised with roots' toApiError. */
export function useApiActionError(inputs: readonly unknown[]): UseActionError {
  return useActionError(inputs, { normalise: toApiError });
}
