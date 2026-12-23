import { CollapsibleSection } from '@mustardseednetworks/ui-shared/CollapsibleSection';
import type React from 'react';
import { useTranslation } from 'react-i18next';
import { useRole } from '../../../contexts/RoleContext';
import { RestartSeedButton } from './RestartSeedButton';

/** Settings > General: restart Seed (D-SEED-126). Administrators only. */
export function RestartSeedSection(): React.ReactElement {
  const { t } = useTranslation('common');
  const { isAdmin } = useRole();

  return (
    <CollapsibleSection
      title={t('restartSeed.title')}
      id="restart-seed-section"
      data-testid="restart-seed-section"
    >
      <div className="stack-sm" data-testid="restart-seed">
        <p className="text-sm text-text-muted">{t('restartSeed.what')}</p>
        {isAdmin ? (
          <RestartSeedButton />
        ) : (
          <p className="text-sm text-text-muted" data-testid="restart-seed-admin-only">
            {t('restartSeed.adminOnly')}
          </p>
        )}
      </div>
    </CollapsibleSection>
  );
}
