/**
 * AppShell — the authenticated application UI.
 *
 * Pure presentation extracted from the former `App` god component (B1): it takes
 * the {@link AppOrchestration} bundle (produced by `useAppOrchestration` in
 * `App`) plus `logout`, assembles the AppContext value and top bar, and renders
 * the router, sidebar layout, routes, drawers, FAB, and command palette. It
 * holds no state of its own — all wiring lives in the orchestration hook.
 */

import { documentTitle } from '@mustardseednetworks/ui-shared/documentTitle';
import { PageHeader } from '@mustardseednetworks/ui-shared/PageHeader';
import { PageLoader } from '@mustardseednetworks/ui-shared/PageLoader';
import type { RailState, RailStatus } from '@mustardseednetworks/ui-shared/RailFooter';
import { useBuildVersion } from '@mustardseednetworks/ui-shared/useBuildVersion';
import { useConnectionStatus } from '@mustardseednetworks/ui-shared/useConnectionStatus';
import type { JSX } from 'react';
import { lazy, type ReactNode, Suspense, useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Redirect, Route, Switch, useLocation } from 'wouter';
import { pingDaemon, probeVersion } from '../api/buildVersion';
import { AppFooter } from '../components/app/AppFooter';
import { CapabilityWarnings } from '../components/app/CapabilityWarnings';
import { ConnectionNotice } from '../components/app/ConnectionNotice';
import { DaemonBanner } from '../components/app/DaemonBanner';
import { InterfaceUnusableNotice } from '../components/app/InterfaceUnusableNotice';
import { LicenseNotice } from '../components/app/LicenseNotice';
import { UpdateNotice } from '../components/app/UpdateNotice';
import { useInterfaceApproval } from '../components/app/useInterfaceApproval';
import { useInterfaceSlot } from '../components/app/useInterfaceSlot';
import { PageErrorBoundary } from '../components/PageErrorBoundary';
import { CommandPalette } from '../components/ui/CommandPalette';
import { Fab } from '../components/ui/Fab';
import { InterfaceNotice } from '../components/ui/InterfaceNotice';
import { AppContext, type AppContextValue } from '../contexts/AppContext';
import { useDeviceIdentity } from '../hooks/useDeviceIdentity';
import { useIsPhone } from '../hooks/useIsPhone';
import { useNavGroups } from '../navGroups';
import { type PageConfig, usePages } from '../pageRegistry';
import { NotFoundPage } from '../pages/NotFoundPage';
import { cn, section } from '../styles/theme';
import { renderBreadcrumbLink } from '../ui/renderBreadcrumbLink';
import { type SidebarFooterConfig, SidebarLayout } from '../ui/Sidebar';
import type { AppOrchestration } from './useAppOrchestration';

// The drawers and the profile manager are most of the shell's code and open
// on demand, so their chunks load on first open rather than with the shell.
const SettingsDrawer = lazy(() =>
  import('../components/settings/SettingsDrawer').then((m) => ({ default: m.SettingsDrawer })),
);
const HelpDrawer = lazy(() =>
  import('../components/help/HelpDrawer').then((m) => ({ default: m.HelpDrawer })),
);
const ProfileManagement = lazy(() =>
  import('../components/profiles/ProfileManagement').then((m) => ({
    default: m.ProfileManagement,
  })),
);

interface AppShellProps {
  orchestration: AppOrchestration;
  logout: () => void;
  /** The last sign-out could not be confirmed, so the session may be live */
  logoutFailed?: boolean;
}

export function AppShell({ orchestration, logout, logoutFailed }: AppShellProps): JSX.Element {
  const navGroups = useNavGroups();
  const pages = usePages();
  const isPhone = useIsPhone();
  const { name: deviceName } = useDeviceIdentity();
  const { version: appVersion } = useBuildVersion(probeVersion);
  const { status: daemonStatus } = useConnectionStatus(pingDaemon);
  const [location] = useLocation();
  const {
    cards,
    loading,
    isWifi,
    currentInterface,
    cardSettings,
    displayOptions,
    networkDiscovery,
    scanError,
    triggerDeviceScan,
    registerTraceHopHandler,
    registerPathMonitorHandler,
    channelGraphData,
    channelGraphLoading,
    capabilities,
    sseStatus,
    reconnect,
    interfaces,
    refreshInterfaces,
    hasWifiInterface,
    changeInterface,
    selectAutomatically,
    interfaceSelection,
    interfaceWarning,
    interfaceError,
    switchToInterfaceType,
    toggleTheme,
    isDark,
    recommendedEthernet,
    profilesOpen,
    settingsOpen,
    settingsSection,
    helpOpen,
    helpSection,
    openProfiles,
    closeProfiles,
    openSettings,
    openApiTokens,
    closeSettings,
    openHelp,
    closeHelp,
    paletteOpen,
    setPaletteOpen,
  } = orchestration;

  const routePath = location.replace(/\/+$/, '') || '/';
  const previousPath = useRef(routePath);
  useEffect(() => {
    if (routePath !== previousPath.current) {
      previousPath.current = routePath;
      closeHelp();
    }
  }, [routePath, closeHelp]);

  // Each drawer mounts on its first open and then stays mounted, so the state
  // it keeps between openings survives the lazy load.
  const [settingsMounted, setSettingsMounted] = useState(settingsOpen);
  if (settingsOpen && !settingsMounted) {
    setSettingsMounted(true);
  }
  const [helpMounted, setHelpMounted] = useState(helpOpen);
  if (helpOpen && !helpMounted) {
    setHelpMounted(true);
  }

  const openPageHelp = (): void =>
    openHelp(pages.find((page) => page.path === routePath)?.help ?? 'link');

  const appContextValue: AppContextValue = {
    cards,
    loading,
    isWifi,
    currentInterface,
    cardSettings,
    displayOptions,
    networkDiscovery,
    scanError,
    triggerDeviceScan,
    registerTraceHopHandler,
    registerPathMonitorHandler,
    channelGraphData,
    channelGraphLoading,
    openSettings,
    openHelp,
  };

  const { t } = useTranslation();
  // Literal keys rather than `t(`railDetail.${state}`)`: the fleet key checker
  // cannot resolve a computed key, so an interpolated one reads as orphaned
  // translations.
  const railStatuses: Record<RailState, RailStatus> = {
    connected: {
      state: 'connected',
      label: t('status.connected'),
      detail: t('railDetail.connected'),
    },
    reconnecting: {
      state: 'reconnecting',
      label: t('status.reconnecting'),
      detail: t('railDetail.reconnecting'),
    },
    disconnected: {
      state: 'disconnected',
      label: t('status.disconnected'),
      detail: t('railDetail.disconnected'),
    },
    degraded: {
      state: 'degraded',
      label: t('status.degraded'),
      detail: t('railDetail.degraded'),
    },
  };
  // A failed event stream with a reachable daemon is a part failing; with an
  // unreachable one it is the whole product. A licence without the stream
  // leaves the daemon's own reachability as the state (#4149).
  const daemonRailState: Record<typeof daemonStatus, RailState> = {
    connected: 'connected',
    checking: 'reconnecting',
    disconnected: 'disconnected',
  };
  const railStateOf: Record<typeof sseStatus, RailState> = {
    connected: 'connected',
    connecting: 'reconnecting',
    disconnected: 'disconnected',
    error: daemonStatus === 'disconnected' ? 'disconnected' : 'degraded',
    off: daemonRailState[daemonStatus],
  };
  const railState = railStateOf[sseStatus];
  const approval = useInterfaceApproval({ interfaces, refreshInterfaces });
  const interfaceSlot = useInterfaceSlot({
    interfaces,
    currentInterface,
    isWifi,
    hasWifiInterface,
    isAutomatic: interfaceSelection?.automatic ?? false,
    onInterfaceChange: changeInterface,
    onAutomatic: selectAutomatically,
    switchToInterfaceType,
    ...(recommendedEthernet ? { recommendedEthernet } : {}),
    approve: approval.approve,
  });
  const footer: SidebarFooterConfig = {
    status: railStatuses[railState],
    productSlot: interfaceSlot,
    help: { label: t('accessibility.openHelp'), onClick: openPageHelp },
    settings: { label: t('accessibility.openSettings'), onClick: openSettings },
    theme: {
      label: isDark ? t('accessibility.switchToLightMode') : t('accessibility.switchToDarkMode'),
      onClick: toggleTheme,
      isDark,
    },
    signOut: { label: t('buttons.logout'), onClick: logout },
    ...(appVersion ? { version: { value: appVersion, label: t('labels.version') } } : {}),
  };

  return (
    <AppContext.Provider value={appContextValue}>
      <SidebarLayout groups={navGroups} deviceName={deviceName} footer={footer}>
        {/* sm:pb-40 keeps the end of every page scrollable clear of the Run All
            Tests button, which floats over the bottom 136px from sm up: without
            it the last controls on /path and /device-configs sat under the
            button and could not be pressed (#4144). */}
        <div className={cn(section.width.xl, 'mx-auto sm:pb-40')}>
          <div className="*:mb-4">
            {daemonStatus === 'disconnected' ? (
              <DaemonBanner />
            ) : (
              <ConnectionNotice status={sseStatus} onReconnect={reconnect} />
            )}
            <LicenseNotice />
            <CapabilityWarnings capabilities={capabilities} />
            <UpdateNotice />
            <InterfaceUnusableNotice
              selection={interfaceSelection}
              onSwitch={interfaceSlot.onSelect}
            />
            <InterfaceNotice warning={interfaceWarning} error={approval.error ?? interfaceError} />
            {logoutFailed ? (
              <div
                role="alert"
                data-testid="logout-error"
                className="pad-sm body-small border border-status-error/20 bg-status-error/10 text-status-error-strong"
              >
                {t('errors.logoutFailed')}
              </div>
            ) : null}
          </div>

          <PageErrorBoundary key={routePath}>
            <Suspense fallback={<PageLoader label={t('status.loading')} />}>
              <Switch>
                <Route path="/">
                  <Redirect to="/link" replace={true} />
                </Route>
                {pages.map((page) => (
                  <Route key={page.path} path={page.path}>
                    <PageWithHeader page={page} onOpenHelp={openHelp}>
                      <page.component />
                    </PageWithHeader>
                  </Route>
                ))}
                <Route>
                  <NotFoundPage />
                </Route>
              </Switch>
            </Suspense>
          </PageErrorBoundary>

          <AppFooter />
        </div>
      </SidebarLayout>

      {/* Settings Drawer - shows interface-specific settings (#754). One
          boundary per drawer, so loading one never blanks another. */}
      <Suspense fallback={null}>
        {settingsMounted ? (
          <SettingsDrawer
            isOpen={settingsOpen}
            section={settingsSection}
            onClose={closeSettings}
            version={appVersion}
            isWifi={isWifi}
            currentInterface={currentInterface}
            onManageProfiles={openProfiles}
          />
        ) : null}
      </Suspense>

      {/* Help Drawer - data-driven, with TOC, search, and real content */}
      <Suspense fallback={null}>
        {helpMounted ? (
          <HelpDrawer
            isOpen={helpOpen}
            onClose={closeHelp}
            version={appVersion}
            section={helpSection}
          />
        ) : null}
      </Suspense>

      {/* Profile Management Modal (#754) */}
      <Suspense fallback={null}>
        {profilesOpen ? <ProfileManagement onClose={closeProfiles} /> : null}
      </Suspense>

      {/* Run All Tests. On a phone this control lives in the page header
          instead (see PageWithHeader): the fixed layer has nowhere to sit at
          390px, because /link's status band occupies y 544-827 of an 844px
          viewport and a bottom-right FAB covers the figures at any offset
          (#2646). Rendered here only above the sm breakpoint, so exactly one
          run control is ever in the tree. z-30 is above page content and below
          the menu's scrim (z-40), drawers and dialogs (z-50 up), so it cannot be
          pressed through one. */}
      {isPhone ? null : (
        <div className="fixed bottom-0 right-0 pointer-events-none z-30">
          <Fab className="pointer-events-auto absolute bottom-20 right-6" />
        </div>
      )}

      {/* Command palette (Cmd+K / Ctrl+K) */}
      <CommandPalette
        groups={navGroups}
        open={paletteOpen}
        onOpenChange={setPaletteOpen}
        onOpenSettings={openSettings}
        onOpenApiTokens={openApiTokens}
        onOpenHelp={openPageHelp}
        onToggleTheme={toggleTheme}
        isDark={isDark}
      />
    </AppContext.Provider>
  );
}

/**
 * PageWithHeader renders the section frame every routed page shares —
 * breadcrumbs plus the page header — from the registry entry rather
 * than from the page body. Pages render only their own content.
 *
 * It also owns `document.title`. Nothing set it per route before, so every
 * page, bookmark and browser-history entry read the bare product name from
 * index.html and a user with several tabs open could not tell them apart
 * (#2645). The title is the registry's label, so it is the same string as the
 * rail item, the breadcrumb and the H1, in the fleet's one format
 * ("Label · Seed"), which the shared documentTitle() builds.
 */
function PageWithHeader({
  page,
  onOpenHelp,
  children,
}: {
  page: PageConfig;
  onOpenHelp: (section: string) => void;
  children: ReactNode;
}) {
  const isPhone = useIsPhone();
  const helpSection = page.help;
  const { t } = useTranslation('common');
  const productName = t('app.title');

  useEffect(() => {
    document.title = documentTitle(page.label, productName);
  }, [page.label, productName]);

  return (
    <section className="stack-xl">
      <PageHeader
        kicker={page.eyebrow}
        title={page.label}
        subtitle={page.description}
        // Home, then the rail group the page sits under (the same string as
        // the kicker), then the page. Groups have no page of their own, so
        // the middle crumb is text, not a link; Devices under Devices would
        // only say the same word twice, so a group named like its page is left out.
        breadcrumbs={[
          { label: t('accessibility.home'), href: '/' },
          ...(page.eyebrow === page.label ? [] : [{ label: page.eyebrow }]),
          { label: page.label },
        ]}
        breadcrumbsLabel={t('accessibility.breadcrumb')}
        renderBreadcrumbLink={renderBreadcrumbLink}
        // On a phone the run control is a labelled button here rather than a
        // FAB on the fixed layer, which had nowhere to sit clear of the page's
        // own content (#2646). Above `sm` it stays a FAB, rendered by AppShell.
        actions={isPhone ? <Fab variant="inline" /> : undefined}
        {...(helpSection
          ? {
              help: {
                label: t('accessibility.openPageHelp', { title: page.label }),
                onClick: () => onOpenHelp(helpSection),
              },
            }
          : {})}
      />
      {children}
    </section>
  );
}
