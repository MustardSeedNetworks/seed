/** Settings section for the theme, the language and the measurement units. */

import { CollapsibleSection } from '@mustardseednetworks/ui-shared/CollapsibleSection';
import { FormField } from '@mustardseednetworks/ui-shared/FormField';
import { SegmentedControl } from '@mustardseednetworks/ui-shared/SegmentedControl';
import { Select } from '@mustardseednetworks/ui-shared/Select';
import type React from 'react';
import { useTranslation } from 'react-i18next';
import { useRole } from '../../../contexts/RoleContext';
import i18n, { languages } from '../../../i18n';
import { LogComponents, logger } from '../../../lib/logger';
import { icon as iconTokens, layout } from '../../../styles/theme';
import { ApiActionError, useApiActionError } from '../../ui/ApiActionError';
import { Palette } from '../../ui/Icons';

interface AppearanceSettingsProps {
  theme: 'light' | 'dark' | 'system';
  setTheme: (theme: 'light' | 'dark' | 'system') => void;
  unitSystem: 'sae' | 'metric';
  setUnitSystem: (unit: 'sae' | 'metric') => void;
}

function toTheme(value: string): 'light' | 'dark' | 'system' {
  if (value === 'light' || value === 'dark') {
    return value;
  }
  return 'system';
}

export function AppearanceSettings({
  theme,
  setTheme,
  unitSystem,
  setUnitSystem,
}: AppearanceSettingsProps): React.ReactElement {
  const { t } = useTranslation('settings');
  const { canWrite } = useRole();
  const readOnlyReason = canWrite ? undefined : t('common.readOnly');
  // Normalize language code (e.g., "en-US" -> "en") and validate against supported languages
  const detectedLanguage = i18n.language?.split('-')[0] || 'en';
  const supportedCodes = languages.map((l) => l.code);
  const currentLanguage = supportedCodes.includes(
    detectedLanguage as (typeof supportedCodes)[number],
  )
    ? detectedLanguage
    : 'en';

  // Stays until the language changes, so a failed switch is still explained
  // when the operator looks back at the select.
  const languageAction = useApiActionError([currentLanguage]);

  const handleLanguageChange = (langCode: string): void => {
    i18n.changeLanguage(langCode).catch((err: unknown) => {
      logger.error(LogComponents.UI, 'Language change failed', err, { langCode });
      languageAction.setError({
        message: t('appearance.languageFailed'),
        hint: t('appearance.languageFailedHint'),
      });
    });
  };

  return (
    <CollapsibleSection
      readOnlyReason={readOnlyReason}
      data-testid="appearance-settings-section"
      title={
        <div className={layout.inline.default}>
          <Palette className={iconTokens.size.sm} />
          <span>{t('sections.appearance')}</span>
        </div>
      }
      defaultOpen={false}
    >
      <div className="stack-sm">
        <div className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-hairline bg-surface-base p-3">
          <span className="text-sm text-text-primary">{t('appearance.theme')}</span>
          <SegmentedControl
            label={t('appearance.theme')}
            value={theme}
            onChange={(value): void => setTheme(toTheme(value))}
            options={[
              {
                value: 'light',
                label: t('appearance.themeLight'),
                'data-testid': 'theme-light',
              },
              {
                value: 'dark',
                label: t('appearance.themeDark'),
                'data-testid': 'theme-dark',
              },
              { value: 'system', label: t('appearance.themeSystem') },
            ]}
          />
        </div>

        <FormField label={t('appearance.language')}>
          {(control) => (
            <Select
              {...control}
              value={currentLanguage}
              onValueChange={handleLanguageChange}
              options={languages.map((lang) => ({ value: lang.code, label: lang.nativeLabel }))}
            />
          )}
        </FormField>
        <ApiActionError error={languageAction.error} data-testid="language-action-error" />

        <FormField label={t('appearance.measurementUnits')}>
          {(control) => (
            <Select
              {...control}
              value={unitSystem}
              onValueChange={(value): void => setUnitSystem(value === 'metric' ? 'metric' : 'sae')}
              options={[
                { value: 'sae', label: t('appearance.unitSae') },
                { value: 'metric', label: t('appearance.unitMetric') },
              ]}
            />
          )}
        </FormField>
      </div>
    </CollapsibleSection>
  );
}
