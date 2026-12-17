/**
 * InterfaceNotice: what the last interface switch said, kept on screen until
 * the next switch. The selector lives in the rail footer's fixed slot, which
 * has no room for a message, so the notice sits at the top of the page content
 * the switch changes.
 *
 * `warning` is a switch the server accepted with a caveat (200 with `warning`
 * and `warningHint`); `error` is a switch it refused.
 */

import type { ActionErrorValue } from '@mustardseednetworks/ui-shared/ActionError';
import { Alert } from '@mustardseednetworks/ui-shared/Alert';
import { useTranslation } from 'react-i18next';
import { ApiActionError } from './ApiActionError';

interface InterfaceNoticeProps {
  warning: ActionErrorValue | null;
  error: ActionErrorValue | null;
}

export function InterfaceNotice({ warning, error }: InterfaceNoticeProps) {
  const { t } = useTranslation('common');
  return (
    <>
      {warning ? (
        <Alert tone="warning" data-testid="interface-warning">
          <p>{warning.message}</p>
          {warning.hint ? (
            <p className="mt-1">
              <span className="font-medium">{t('actionError.nextStep')}: </span>
              {warning.hint}
            </p>
          ) : null}
        </Alert>
      ) : null}
      <ApiActionError error={error} data-testid="interface-action-error" />
    </>
  );
}
