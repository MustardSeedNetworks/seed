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

// The palette has already closed when navigation fails; the page the operator
// asked for just did not load, so the cause goes to the log.
function logNavigationFailure(err: unknown, path: string): void {
  logger.error(LogComponents.UI, 'Command palette navigation failed', err, { path });
}

export function CommandPalette(
  props: Omit<CommandPaletteProps, 'labels' | 'navigate' | 'onNavigateError'>,
) {
  const [, navigate] = useLocation();
  const { t } = useTranslation('common');
  return (
    <SharedCommandPalette
      {...props}
      navigate={navigate}
      onNavigateError={logNavigationFailure}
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
