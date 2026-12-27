/**
 * SettingsDrawer footer: Logs (debug) viewer, Export download link,
 * About blurb. Pulled out so SettingsDrawer.tsx can shrink.
 */

import { Button, ButtonLink } from '@mustardseednetworks/ui-shared/Button';
import { Download } from 'lucide-react';
import type { JSX } from 'react';
import { useTranslation } from 'react-i18next';
import { useRole } from '../../contexts/RoleContext';
import { cn, icon as iconTokens, radius, spacing } from '../../styles/theme';

const API_BASE: string = import.meta.env.VITE_API_BASE || '';

interface SettingsDrawerFooterProps {
  version: string;
  fetchLogPreview: () => Promise<void> | void;
  logLoading: boolean;
  logError: string | null;
  logPreview: string[];
}

export function SettingsDrawerFooter({
  version,
  fetchLogPreview,
  logLoading,
  logError,
  logPreview,
}: SettingsDrawerFooterProps): JSX.Element {
  const { t } = useTranslation(['settings', 'common']);
  const { isAdmin, loading: roleLoading, error: roleError } = useRole();

  return (
    <>
      {/* Logs (debug) */}
      <section className={cn(spacing.padding.top.section, 'border-t border-surface-border')}>
        <div className="flex items-start justify-between">
          <div>
            <h3 className="body-small font-medium text-text-muted">{t('logs.title')}</h3>
            <p className="caption text-text-muted">{t('logs.description')}</p>
            {isAdmin || roleLoading ? null : (
              <p data-testid="settings-logs-admin-only" className="caption text-text-muted">
                {roleError ?? t('common:logs.adminOnly')}
              </p>
            )}
          </div>
          {isAdmin ? (
            <Button
              variant="secondary"
              size="sm"
              onClick={fetchLogPreview}
              data-testid="settings-logs-view"
            >
              {logLoading ? t('logs.loading') : t('logs.view')}
            </Button>
          ) : null}
        </div>
        {isAdmin && logError ? (
          <p className={cn('caption text-status-error', spacing.margin.top.inline)}>{logError}</p>
        ) : null}
        {isAdmin && !logError && logPreview.length > 0 ? (
          <pre
            className={cn(
              spacing.margin.top.inline,
              'max-h-48 overflow-y-auto text-xs bg-surface-base border border-surface-border',
              radius.md,
              spacing.chip.lg,
              'text-text-primary whitespace-pre-wrap',
            )}
          >
            {logPreview.join('\n')}
          </pre>
        ) : null}
      </section>
      {/* Export Section */}
      <section className={cn(spacing.padding.top.section, 'border-t border-surface-border')}>
        <h3 className={cn('body-small font-medium text-text-muted', spacing.margin.bottom.heading)}>
          {t('export.title')}
        </h3>
        <ButtonLink
          href={`${API_BASE}/api/v1/reporting/export`}
          download="seed-export.json"
          icon={<Download className={iconTokens.size.sm} aria-hidden="true" />}
          className="w-full"
        >
          {t('export.download')}
        </ButtonLink>
        <p className={cn('caption text-text-muted', spacing.margin.top.inline)}>
          {t('export.description')}
        </p>
      </section>
      {/* About Section */}
      <section className={cn(spacing.padding.top.section, 'border-t border-surface-border')}>
        <h3 className={cn('body-small font-medium text-text-muted', spacing.margin.bottom.inline)}>
          {t('about.title')}
        </h3>
        <p className="caption text-text-muted">
          {t('about.appName')} {version}
          <br />
          {t('about.description')}
        </p>
        <a
          href="/licenses.txt"
          target="_blank"
          rel="noopener noreferrer"
          data-testid="settings-built-in-licenses"
          className={cn('caption text-brand-primary hover:underline', spacing.margin.top.inline)}
        >
          {t('about.licenses')}
        </a>
      </section>
    </>
  );
}
