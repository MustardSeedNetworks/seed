/** The Link card: whether it shows, and whether Run All Tests includes it. */

import { CollapsibleSection } from '@mustardseednetworks/ui-shared/CollapsibleSection';
import { Toggle } from '@mustardseednetworks/ui-shared/Toggle';
import type React from 'react';
import { useTranslation } from 'react-i18next';
import { useRole } from '../../../contexts/RoleContext';
import { icon as iconTokens, layout } from '../../../styles/theme';
import type { CardSettings } from '../../../types/settings';
import { PlugZap } from '../../ui/Icons';

interface LinkSettingsProps {
  /** Card settings for visibility and FAB configuration */
  cardSettings: CardSettings;
  /** Update card settings (triggers auto-save to profile) */
  updateCardSettings: (updates: Partial<CardSettings>) => void;
}

export function LinkSettings({
  cardSettings,
  updateCardSettings,
}: LinkSettingsProps): React.ReactElement {
  const { t } = useTranslation('settings');
  const { canWrite } = useRole();
  const readOnlyReason = canWrite ? undefined : t('common.readOnly');

  return (
    <CollapsibleSection
      readOnlyReason={readOnlyReason}
      title={
        <div className={layout.inline.default}>
          <PlugZap className={iconTokens.size.sm} />
          <span>{t('sections.link')}</span>
        </div>
      }
      defaultOpen={false}
    >
      <div className="stack">
        {/* Card Visibility & FAB Controls */}
        <div className="stack-sm">
          <Toggle
            label={t('common.showCard')}
            description={t('common.showCardDesc')}
            checked={cardSettings.link.enabled}
            onChange={(checked: boolean): void =>
              updateCardSettings({
                link: { ...cardSettings.link, enabled: checked },
              })
            }
            className="rounded-lg border border-surface-border bg-surface-base p-3"
          />
          <Toggle
            label={t('common.runOnFab')}
            description={t('common.runOnFabDesc')}
            checked={cardSettings.link.autoRunOnLink}
            onChange={(checked: boolean): void =>
              updateCardSettings({
                link: { ...cardSettings.link, autoRunOnLink: checked },
              })
            }
            className="rounded-lg border border-surface-border bg-surface-base p-3"
          />
        </div>
      </div>
    </CollapsibleSection>
  );
}
