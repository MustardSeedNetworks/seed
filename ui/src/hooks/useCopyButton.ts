import type { CopyButtonProps } from '@mustardseednetworks/ui-shared/CopyButton';
import { useTranslation } from 'react-i18next';
import { LogComponents, logger } from '../lib/logger';

const logFailure = (error: unknown): void =>
  logger.warn(LogComponents.UI, 'Copying to the clipboard failed', error);

/** Seed's labels and log for the shared CopyButton. */
export function useCopyButton(): Pick<CopyButtonProps, 'labels' | 'onError'> {
  const { t } = useTranslation('common');
  return {
    labels: {
      copy: t('copyButton.copy'),
      copied: t('copyButton.copied'),
      failed: t('copyButton.failed'),
    },
    onError: logFailure,
  };
}
