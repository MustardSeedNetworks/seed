import { Button } from '@mustardseednetworks/ui-shared/Button';
import { Modal } from '@mustardseednetworks/ui-shared/Modal';
import type React from 'react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { reloadPage, restartSeed } from '../../../api/restart';
import { ApiActionError, useApiActionError } from '../../ui/ApiActionError';

/**
 * Restart Seed after a confirmation, for an administrator. The server asks for
 * the password step-up (ADR 0036). Once the restarted daemon answers, the page
 * reloads to sign-in: the restart ends every session.
 */
export function RestartSeedButton(): React.ReactElement {
  const { t } = useTranslation('common');
  const [confirming, setConfirming] = useState(false);
  const [restarting, setRestarting] = useState(false);
  const action = useApiActionError([]);

  const restart = async (): Promise<void> => {
    setConfirming(false);
    setRestarting(true);
    const result = await action.run(restartSeed);
    if (result.ok) {
      reloadPage();
      return;
    }
    setRestarting(false);
  };

  return (
    <>
      <Button
        variant="secondary"
        size="sm"
        loading={restarting}
        onClick={() => setConfirming(true)}
        data-testid="restart-seed-open"
      >
        {restarting ? t('restartSeed.restarting') : t('restartSeed.button')}
      </Button>
      <ApiActionError error={action.error} data-testid="restart-seed-error" />
      <Modal
        open={confirming}
        onClose={() => setConfirming(false)}
        title={t('restartSeed.confirmTitle')}
        closeLabel={t('buttons.close')}
        size="sm"
        data-testid="restart-seed-dialog"
        footer={
          <>
            <Button onClick={() => setConfirming(false)} data-autofocus="">
              {t('buttons.cancel')}
            </Button>
            <Button
              variant="destructive"
              onClick={() => void restart()}
              data-testid="restart-seed-confirm"
            >
              {t('restartSeed.confirm')}
            </Button>
          </>
        }
      >
        <p data-testid="restart-seed-warning">{t('restartSeed.warning')}</p>
      </Modal>
    </>
  );
}
