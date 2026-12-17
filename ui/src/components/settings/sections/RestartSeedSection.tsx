import { Button } from '@mustardseednetworks/ui-shared/Button';
import { CollapsibleSection } from '@mustardseednetworks/ui-shared/CollapsibleSection';
import { Modal } from '@mustardseednetworks/ui-shared/Modal';
import type React from 'react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { restartSeed } from '../../../api/restart';
import { useRole } from '../../../contexts/RoleContext';
import { ApiActionError, useApiActionError } from '../../ui/ApiActionError';

/**
 * Settings > General: restart Seed (D-SEED-126). Administrators only, and the
 * server asks for the password step-up (ADR 0036). Once the restarted daemon
 * answers, the page reloads to sign-in: the restart ends every session.
 */
export function RestartSeedSection(): React.ReactElement {
  const { t } = useTranslation('common');
  const { isAdmin } = useRole();
  const [confirming, setConfirming] = useState(false);
  const [restarting, setRestarting] = useState(false);
  const action = useApiActionError([]);

  const restart = async (): Promise<void> => {
    setConfirming(false);
    setRestarting(true);
    const result = await action.run(restartSeed);
    if (result.ok) {
      window.location.reload();
      return;
    }
    setRestarting(false);
  };

  return (
    <CollapsibleSection
      title={t('restartSeed.title')}
      id="restart-seed-section"
      data-testid="restart-seed-section"
    >
      <div className="stack-sm" data-testid="restart-seed">
        <p className="text-sm text-text-muted">{t('restartSeed.what')}</p>
        {isAdmin ? (
          <Button
            variant="secondary"
            size="sm"
            loading={restarting}
            onClick={() => setConfirming(true)}
            data-testid="restart-seed-open"
          >
            {restarting ? t('restartSeed.restarting') : t('restartSeed.button')}
          </Button>
        ) : (
          <p className="text-sm text-text-muted" data-testid="restart-seed-admin-only">
            {t('restartSeed.adminOnly')}
          </p>
        )}
        <ApiActionError error={action.error} data-testid="restart-seed-error" />
      </div>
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
    </CollapsibleSection>
  );
}
