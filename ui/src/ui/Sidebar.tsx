/**
 * The shell's layout: the shared rail, or the phone menu below `lg`, beside
 * the page. What they look like and do lives in ui-shared (`AppRail`,
 * `MobileNav`), the same in every product; Seed passes its pages, its mark and
 * its texts.
 */

import type { AppNavGroup, AppNavProps } from '@mustardseednetworks/ui-shared/AppNav';
import { AppRail } from '@mustardseednetworks/ui-shared/AppRail';
import { SIBLINGS_PATH } from '@mustardseednetworks/ui-shared/AppSwitcher';
import { MobileNav } from '@mustardseednetworks/ui-shared/MobileNav';
import { SkipLink } from '@mustardseednetworks/ui-shared/SkipLink';
import type { ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { useLocation } from 'wouter';
import { api } from '../api/client';
import msnLogo from '../assets/msn-logo.svg';
import { SeedLogo } from '../components/app/SeedLogo';
import { safeStorage } from '../utils/storage';
import { renderNavLink } from './renderNavLink';

const loadSiblings = (): Promise<unknown> => api.get<unknown>(SIBLINGS_PATH);

/** What the rail footer needs from the product; the layout adds the apps and the company mark. */
export type SidebarFooterConfig = Omit<AppNavProps['footer'], 'apps' | 'mark'>;

interface SidebarLayoutProps {
  groups: readonly AppNavGroup[];
  children: ReactNode;
  footer: SidebarFooterConfig;
  /**
   * The operator's name for this device (#195), shown under the product
   * name so several open tabs can be told apart. Empty or absent shows
   * nothing.
   */
  deviceName?: string;
}

export function SidebarLayout({ groups, children, footer, deviceName }: SidebarLayoutProps) {
  const { t } = useTranslation();
  const [currentPath] = useLocation();
  const nav: AppNavProps = {
    groups,
    currentPath,
    renderLink: renderNavLink,
    brand: {
      mark: <SeedLogo className="h-9 w-9 shrink-0" />,
      name: t('app.title'),
      ...(deviceName ? { deviceName } : {}),
    },
    footer: {
      ...footer,
      apps: { label: t('shell.apps'), load: loadSiblings },
      mark: { src: msnLogo, name: t('footer.company') },
    },
    labels: {
      navigation: t('accessibility.navigationRail'),
      menu: t('accessibility.navigationMenu'),
      openMenu: t('accessibility.openMenu'),
      closeMenu: t('accessibility.closeMenu'),
      collapse: t('accessibility.collapseSidebar'),
      expand: t('accessibility.expandSidebar'),
    },
  };

  return (
    <div className="min-h-screen text-text-primary bg-gradient-to-br from-surface-base via-surface-raised to-surface-deep lg:flex">
      <SkipLink label={t('accessibility.skipToMainContent')} />
      <MobileNav {...nav} />
      <AppRail {...nav} storage={safeStorage} />
      <main id="main-content" tabIndex={-1} className="min-w-0 flex-1 focus:outline-none">
        <div className="pad">{children}</div>
      </main>
    </div>
  );
}
