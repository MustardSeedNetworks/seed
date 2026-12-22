/**
 * LTI / LMS education endpoint editor.
 *
 * Split out of HealthChecksSettingsSpecialty, which composes it with the
 * other specialty-protocol editors. Owns its own useArrayItem CRUD helpers
 * so the parent only forwards testsSettings + setter.
 */

import { Button } from '@mustardseednetworks/ui-shared/Button';
import type React from 'react';
import type { JSX } from 'react';
import { useTranslation } from 'react-i18next';
import { useArrayItem } from '../../../../hooks/useArrayItem';
import { cn, layout, spacing } from '../../../../styles/theme';
import type { TestsSettings } from '../../../../types/settings';
import { SignInCheckRow } from '../SignInCheckRow';

interface EducationEndpointsProps {
  testsSettings: TestsSettings;
  setTestsSettings: React.Dispatch<React.SetStateAction<TestsSettings>>;
}

export function EducationEndpoints({
  testsSettings,
  setTestsSettings,
}: EducationEndpointsProps): JSX.Element {
  const { t } = useTranslation('settings');

  const { add: addLtiEndpoint, remove: removeLtiEndpoint } = useArrayItem(
    setTestsSettings,
    'ltiEndpoints',
    () => ({
      name: '',
      launchUrl: 'https://',
      authType: 'none' as const,
      enabled: true,
    }),
  );

  return (
    <>
      {/* LTI/LMS Education Endpoints */}
      <div className={cn('border-t border-surface-border', spacing.padding.top.heading)}>
        <div className={cn(layout.flex.between, spacing.margin.bottom.inline)}>
          <span className="caption text-text-muted font-medium">{t('health.ltiEndpoints')}</span>
          <Button variant="link" size="sm" onClick={addLtiEndpoint}>
            {t('common.add')}
          </Button>
        </div>
        <p className={cn('caption text-text-muted', spacing.margin.bottom.inline)}>
          {t('health.ltiDescription')}
        </p>
        {(testsSettings.ltiEndpoints ?? []).map((endpoint) => (
          <SignInCheckRow
            key={endpoint.id}
            kind="lti"
            check={{ ...endpoint, address: endpoint.launchUrl }}
            addressLabel={t('health.ltiLaunchUrl')}
            addressPlaceholder="https://lms.example.com/lti/launch"
            onChange={({ address: launchUrl = endpoint.launchUrl, ...patch }): void =>
              setTestsSettings((prev) => ({
                ...prev,
                ltiEndpoints: prev.ltiEndpoints.map((row) =>
                  row.id === endpoint.id ? { ...row, ...patch, launchUrl } : row,
                ),
              }))
            }
            onRemove={(): void => removeLtiEndpoint(endpoint.id ?? '')}
          />
        ))}
      </div>
    </>
  );
}
