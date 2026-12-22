/**
 * RTSP video-surveillance endpoint editor.
 *
 * Split out of HealthChecksSettingsSpecialty, which composes it with the
 * other specialty-protocol editors. Owns its own useArrayItem CRUD helpers
 * so the parent only forwards testsSettings + setter.
 */

import { Button } from '@mustardseednetworks/ui-shared/Button';
import { Input } from '@mustardseednetworks/ui-shared/Input';
import type React from 'react';
import type { JSX } from 'react';
import { useTranslation } from 'react-i18next';
import { useArrayItem } from '../../../../hooks/useArrayItem';
import { cn, layout, spacing } from '../../../../styles/theme';
import type { TestsSettings } from '../../../../types/settings';

interface StreamingEndpointsProps {
  testsSettings: TestsSettings;
  setTestsSettings: React.Dispatch<React.SetStateAction<TestsSettings>>;
}

export function StreamingEndpoints({
  testsSettings,
  setTestsSettings,
}: StreamingEndpointsProps): JSX.Element {
  const { t } = useTranslation('settings');

  const {
    add: addRtspEndpoint,
    remove: removeRtspEndpoint,
    update: updateRtspEndpoint,
  } = useArrayItem(setTestsSettings, 'rtspEndpoints', () => ({
    name: '',
    url: 'rtsp://',
    enabled: true,
  }));

  return (
    <>
      {/* RTSP Video Endpoints */}
      <div className={cn('border-t border-surface-border', spacing.padding.top.heading)}>
        <div className={cn(layout.flex.between, spacing.margin.bottom.inline)}>
          <span className="caption text-text-muted font-medium">{t('health.rtspEndpoints')}</span>
          <Button variant="link" size="sm" onClick={addRtspEndpoint}>
            {t('common.add')}
          </Button>
        </div>
        <p className={cn('caption text-text-muted', spacing.margin.bottom.inline)}>
          {t('health.rtspDescription')}
        </p>
        {(testsSettings.rtspEndpoints ?? []).map((endpoint) => (
          <div
            key={endpoint.id}
            className={cn('flex', spacing.gap.compact, spacing.margin.bottom.inline)}
          >
            <div className="w-24 shrink-0">
              <Input
                type="text"
                aria-label={t('common.name')}
                value={endpoint.name}
                onChange={(e: React.ChangeEvent<HTMLInputElement>): void =>
                  updateRtspEndpoint(endpoint.id ?? '', 'name', e.target.value)
                }
                placeholder={t('common.name')}
              />
            </div>
            <div className="min-w-0 flex-1">
              <Input
                type="text"
                aria-label={t('health.streamUrl')}
                value={endpoint.url}
                onChange={(e: React.ChangeEvent<HTMLInputElement>): void =>
                  updateRtspEndpoint(endpoint.id ?? '', 'url', e.target.value)
                }
                placeholder="rtsp://host:554/stream"
              />
            </div>
            <Button
              variant="ghost"
              size="sm"
              onClick={(): void => removeRtspEndpoint(endpoint.id ?? '')}
            >
              {t('common.remove')}
            </Button>
          </div>
        ))}
      </div>
    </>
  );
}
