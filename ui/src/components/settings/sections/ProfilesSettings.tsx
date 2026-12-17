/**
 * Profiles, in Settings > General: which profile is active and the door to
 * managing them. A profile holds the whole configuration, not one test's, so
 * it sits with the device's identity rather than under Tests. It used to be
 * the rail footer's account menu, then a Settings tab of its own.
 */

import type { ActionErrorValue } from '@mustardseednetworks/ui-shared/ActionError';
import { Button } from '@mustardseednetworks/ui-shared/Button';
import { CollapsibleSection } from '@mustardseednetworks/ui-shared/CollapsibleSection';
import { RadioGroup } from '@mustardseednetworks/ui-shared/RadioGroup';
import { Users } from 'lucide-react';
import { type JSX, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useProfileContext } from '../../../contexts/profileContext';
import { icon as iconTokens, layout } from '../../../styles/theme';
import { ApiActionError } from '../../ui/ApiActionError';

interface ProfilesSettingsProps {
  /** Opens the profile manager (create, edit, delete). */
  onManage: () => void;
}

export function ProfilesSettings({ onManage }: ProfilesSettingsProps): JSX.Element {
  const { t } = useTranslation();
  const { profiles, activeProfile, switchProfile, isLoading } = useProfileContext();
  // The refusal stays until the operator picks again; the active profile is
  // unchanged, so the radio already shows which one is still in force.
  const [switchError, setSwitchError] = useState<ActionErrorValue | null>(null);
  const onSwitch = async (id: string): Promise<void> => {
    setSwitchError(null);
    const result = await switchProfile(id);
    if (!result.ok) {
      setSwitchError(result.error);
    }
  };

  return (
    <CollapsibleSection
      data-testid="profiles-settings-section"
      title={
        <div className={layout.inline.default}>
          <Users className={iconTokens.size.sm} />
          <span>{t('profile.profiles')}</span>
        </div>
      }
      defaultOpen={false}
    >
      <div className="space-y-4" data-testid="profiles-settings">
        {profiles.length === 0 ? (
          <p className="text-sm text-text-muted">{t('profile.noProfiles')}</p>
        ) : (
          <RadioGroup
            name="active-profile"
            label={t('profile.switch')}
            value={activeProfile?.id ?? ''}
            onValueChange={(id): void => {
              void onSwitch(id);
            }}
            options={profiles.map((profile) => ({
              value: profile.id,
              label: profile.name,
              disabled: isLoading,
            }))}
          />
        )}
        <ApiActionError error={switchError} data-testid="profiles-switch-action-error" />
        <Button variant="secondary" onClick={onManage} data-testid="settings-profile-manage">
          {t('labels.manageProfiles')}
        </Button>
      </div>
    </CollapsibleSection>
  );
}
