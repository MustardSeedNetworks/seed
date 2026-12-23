/**
 * Roll back: return to the release the last in-place update replaced. The
 * daemon keeps that release, with the data as it stood before the update,
 * only after an in-place update and never on Windows, so this shows only while
 * there is one. Everything saved since that update is discarded, so the
 * confirmation says so and names when. The request takes the password step-up
 * like Install; the shell's step-up dialog asks for it, so the confirmation
 * closes first.
 */

import { Button } from '@mustardseednetworks/ui-shared/Button';
import { ConfirmDialog } from '@mustardseednetworks/ui-shared/ConfirmDialog';
import { useLocale } from '@mustardseednetworks/ui-shared/useLocale';
import type { JSX } from 'react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useUpdateActions } from '../../../hooks/useUpdate';
import type {
  UpdateRollback as RollbackPoint,
  UpdateResponse,
} from '../../../types/generated/update-response';
import { ApiActionError, useApiActionError } from '../../ui/ApiActionError';

interface UpdateRollbackProps {
  point: RollbackPoint;
  /** A request or run is in flight, and a rollback never waits for it. */
  busy: boolean;
}

export function UpdateRollback({ point, busy }: UpdateRollbackProps): JSX.Element {
  const { t } = useTranslation('settings');
  const { t: tCommon } = useTranslation('common');
  const locale = useLocale();
  const { rollback } = useUpdateActions();
  const [confirming, setConfirming] = useState(false);
  const [requesting, setRequesting] = useState(false);
  const action = useApiActionError([]);

  const confirm = async (): Promise<void> => {
    setConfirming(false);
    setRequesting(true);
    await action.run((): Promise<UpdateResponse> => rollback(point.version));
    setRequesting(false);
  };

  return (
    <div data-testid="update-rollback" className="stack-sm">
      <p className="caption text-text-muted">
        {t('update.rollback.available', { version: point.version, current: point.replacedBy })}
      </p>
      <div>
        <Button
          variant="secondary"
          size="sm"
          loading={requesting}
          disabled={busy}
          onClick={(): void => setConfirming(true)}
          data-testid="update-rollback-open"
        >
          {t('update.rollback.button', { version: point.version })}
        </Button>
      </div>
      <ApiActionError error={action.error} data-testid="update-rollback-error" />
      <ConfirmDialog
        open={confirming}
        title={t('update.rollback.confirmTitle', { version: point.version })}
        message={t('update.rollback.confirmMessage', {
          version: point.version,
          time: new Date(point.at).toLocaleString(locale),
        })}
        confirmLabel={t('update.rollback.confirm')}
        cancelLabel={tCommon('buttons.cancel')}
        closeLabel={tCommon('buttons.close')}
        onConfirm={(): void => {
          void confirm();
        }}
        onCancel={(): void => setConfirming(false)}
      />
    </div>
  );
}
