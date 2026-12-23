/**
 * Seed's command palette: the shared cmdk palette with seed's router, copy
 * and logger. Mounted once in AppShell; Cmd+K / Ctrl+K toggles it.
 */
import {
  type CommandPaletteProps,
  CommandPalette as SharedCommandPalette,
} from '@mustardseednetworks/ui-shared/CommandPalette';
import { useTranslation } from 'react-i18next';
import { useLocation } from 'wouter';
import { LogComponents, logger } from '../../lib/logger';
import { Key } from './Icons';

// The palette has already closed when navigation fails; the page the operator
// asked for just did not load, so the cause goes to the log.
function logNavigationFailure(err: unknown, path: string): void {
  logger.error(LogComponents.UI, 'Command palette navigation failed', err, { path });
}

interface SeedCommandPaletteProps
  extends Omit<CommandPaletteProps, 'labels' | 'navigate' | 'onNavigateError' | 'extraActions'> {
  onOpenApiTokens: () => void;
}

export function CommandPalette({ onOpenApiTokens, ...props }: SeedCommandPaletteProps) {
  const [, navigate] = useLocation();
  const { t } = useTranslation('common');
  return (
    <SharedCommandPalette
      {...props}
      navigate={navigate}
      onNavigateError={logNavigationFailure}
      extraActions={[
        {
          id: 'api-tokens',
          label: t('commandPalette.apiTokens'),
          // The hint is searched too, so it carries the other names people use.
          hint: t('commandPalette.apiTokensHint'),
          icon: Key,
          perform: onOpenApiTokens,
        },
      ]}
      labels={{
        dialog: t('commandPalette.label'),
        close: t('accessibility.closeCommandPalette'),
        placeholder: t('commandPalette.placeholder'),
        escape: t('commandPalette.escapeKey'),
        empty: t('labels.noMatches'),
        actions: t('commandPalette.actions'),
        openSettings: t('accessibility.openSettings'),
        openHelp: t('accessibility.openHelp'),
        switchToLight: t('accessibility.switchToLightMode'),
        switchToDark: t('accessibility.switchToDarkMode'),
      }}
    />
  );
}
