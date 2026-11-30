/**
 * Profiles, in Settings > General: which profile is active and the door to
 * managing them. A profile holds the whole configuration, not one test's, so
 * it sits with the device's identity rather than under Tests. It used to be
 * the rail footer's account menu, then a Settings tab of its own.
 */
import { Users } from 'lucide-react';
import type { JSX } from 'react';
import { useTranslation } from 'react-i18next';
import { useProfileContext } from '../../../contexts/profileContext';
import { Button } from '../../../shared/Button';
import { CollapsibleSection } from '../../../shared/CollapsibleSection';
import { RadioGroup } from '../../../shared/RadioGroup';
import { icon as iconTokens, layout } from '../../../styles/theme';

interface ProfilesSettingsProps {
  /** Opens the profile manager (create, edit, delete). */
  onManage: () => void;
}

export function ProfilesSettings({ onManage }: ProfilesSettingsProps): JSX.Element {
  const { t } = useTranslation();
  const { profiles, activeProfile, switchProfile, isLoading } = useProfileContext();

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
              void switchProfile(id);
            }}
            options={profiles.map((profile) => ({
              value: profile.id,
              label: profile.name,
              disabled: isLoading,
            }))}
          />
        )}
        <Button variant="secondary" onClick={onManage} data-testid="settings-profile-manage">
          {t('labels.manageProfiles')}
        </Button>
      </div>
    </CollapsibleSection>
  );
}
