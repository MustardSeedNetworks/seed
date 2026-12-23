/**
 * Page registry — declarative route table for Seed.
 *
 * Every page is lazy-loaded, the Link landing page included, so the
 * initial chunk carries only the shell. The shape mirrors niac's
 * pageRegistry; stem exposes the same surface.
 *
 * The header a page wears is rendered centrally by AppShell from this
 * table, not by the page itself — one edit per route, and page bodies
 * can't drift from the nav label the way hand-rolled headers did.
 */
import { lazyPage } from '@mustardseednetworks/ui-shared/lazyPage';
import type { LucideIcon } from 'lucide-react';
import {
  Activity,
  AppWindow,
  ArrowLeftRight,
  BarChart3,
  Bell,
  CalendarClock,
  ClipboardCheck,
  EthernetPort,
  FileDiff,
  Grid3X3,
  LayoutDashboard,
  Network,
  Route,
  ScrollText,
  Server,
  ServerCog,
  Shield,
  Timer,
  Wifi,
} from 'lucide-react';
import type { ComponentType } from 'react';
import { useTranslation } from 'react-i18next';

const DashboardPage = lazyPage(() => import('./pages/DashboardPage').then((m) => m.DashboardPage));
const LinkPage = lazyPage(() => import('./pages/LinkPage').then((m) => m.LinkPage));
const NetworkPage = lazyPage(() => import('./pages/NetworkPage').then((m) => m.NetworkPage));
const PathAnalysisPage = lazyPage(() =>
  import('./pages/PathAnalysisPage').then((m) => m.PathAnalysisPage),
);
const WifiPage = lazyPage(() => import('./pages/WifiPage').then((m) => m.WifiPage));
const SecurityPage = lazyPage(() => import('./pages/SecurityPage').then((m) => m.SecurityPage));
const PerformancePage = lazyPage(() =>
  import('./pages/PerformancePage').then((m) => m.PerformancePage),
);
const ReportsPage = lazyPage(() => import('./pages/ReportsPage').then((m) => m.ReportsPage));
const LogsPage = lazyPage(() => import('./pages/LogsPage').then((m) => m.LogsPage));
const DevicesPage = lazyPage(() => import('./pages/DevicesPage').then((m) => m.DevicesPage));
const IpamPage = lazyPage(() => import('./pages/IpamPage').then((m) => m.IpamPage));
const LifecyclePage = lazyPage(() => import('./pages/LifecyclePage').then((m) => m.LifecyclePage));
const IpSlaPage = lazyPage(() => import('./pages/IpSlaPage').then((m) => m.IpSlaPage));
const TopologyPage = lazyPage(() => import('./pages/TopologyPage').then((m) => m.TopologyPage));
const InterfacesPage = lazyPage(() =>
  import('./pages/InterfacesPage').then((m) => m.InterfacesPage),
);
const WindowsInventoryPage = lazyPage(() =>
  import('./pages/WindowsInventoryPage').then((m) => m.WindowsInventoryPage),
);
const DeviceConfigsPage = lazyPage(() =>
  import('./pages/DeviceConfigsPage').then((m) => m.DeviceConfigsPage),
);
const FlowsPage = lazyPage(() => import('./pages/FlowsPage').then((m) => m.FlowsPage));
const AutotestPage = lazyPage(() => import('./pages/AutotestPage').then((m) => m.AutotestPage));
const AlertsPage = lazyPage(() => import('./pages/AlertsPage').then((m) => m.AlertsPage));

/**
 * PageConfig is one entry in the route table, resolved at render time
 * via usePages() — label/title/description/eyebrow are translations of
 * the corresponding pages.{i18nKey}.* keys.
 */
export interface PageConfig {
  path: string;
  label: string;
  /** Which sidebar group this route belongs to. */
  group: NavGroupKey;
  /**
   * Kicker above the title. Always the label of `group`, so the kicker and
   * the rail heading are one string resolved once (#2645).
   */
  eyebrow: string;
  title: string;
  description: string;
  icon: LucideIcon;
  iconColorClass?: string;
  component: ComponentType;
  /**
   * Id of the HelpDrawer section this page's (?) opens. Omit to hide the
   * button. Kept explicit rather than derived from i18nKey so a page may
   * point at a shared section, and so additions are visible in review —
   * helpRouteCoverage.test.ts holds every route to having one.
   */
  help?: string;
}

/**
 * PageI18nKey is the closed set of pages.* namespaces that carry a
 * matching {label,title,description} triple. Kept strict so adding a
 * new route forces a corresponding locale entry.
 */
type PageI18nKey =
  | 'dashboard'
  | 'link'
  | 'network'
  | 'path'
  | 'wifi'
  | 'security'
  | 'performance'
  | 'reports'
  | 'logs'
  | 'pollingTargets'
  | 'ipam'
  | 'lifecycle'
  | 'ipSla'
  | 'autotest'
  | 'topology'
  | 'interfaces'
  | 'deviceConfigs'
  | 'windowsInventory'
  | 'flows'
  | 'alerts';

/**
 * The sidebar groups, as `pages.groups.*` names them. A route declares its
 * group here and nowhere else: the rail reads it (navGroups.ts), and the
 * page's eyebrow is the group's own label, so the kicker over a page title
 * cannot contradict the heading the rail files it under. Before this,
 * `network` carried a hand-written eyebrow naming one group while the rail
 * filed it under another (#2645).
 */
export type NavGroupKey =
  | 'overview'
  | 'thisDevice'
  | 'tests'
  | 'devices'
  | 'networkMonitoring'
  | 'reports'
  | 'system';

/**
 * PageDef is the static, language-agnostic definition. The matching
 * translation lives at pages.{i18nKey}.{label,title,description} in
 * internal/i18n/locales/{en,es}/pages.json.
 */
interface PageDef {
  path: string;
  i18nKey: PageI18nKey;
  /** Which sidebar group this route belongs to; also its eyebrow. */
  group: NavGroupKey;
  icon: LucideIcon;
  iconColorClass?: string;
  component: ComponentType;
  help?: string;
}

const staticPages: PageDef[] = [
  {
    path: '/dashboard',
    group: 'overview',
    i18nKey: 'dashboard',
    icon: LayoutDashboard,
    iconColorClass: 'text-module-telemetry',
    component: DashboardPage,
    help: 'dashboard',
  },
  {
    path: '/link',
    group: 'thisDevice',
    i18nKey: 'link',
    icon: Network,
    iconColorClass: 'text-module-telemetry',
    component: LinkPage,
    help: 'link',
  },
  {
    path: '/network',
    group: 'thisDevice',
    i18nKey: 'network',
    icon: Server,
    iconColorClass: 'text-module-telemetry',
    component: NetworkPage,
    help: 'network',
  },
  {
    path: '/autotest',
    group: 'tests',
    i18nKey: 'autotest',
    icon: ClipboardCheck,
    iconColorClass: 'text-module-telemetry',
    component: AutotestPage,
    help: 'autotest',
  },
  {
    path: '/path',
    group: 'tests',
    i18nKey: 'path',
    icon: Route,
    iconColorClass: 'text-module-path',
    component: PathAnalysisPage,
    help: 'path',
  },
  {
    path: '/wifi',
    group: 'thisDevice',
    i18nKey: 'wifi',
    icon: Wifi,
    iconColorClass: 'text-module-wifi',
    component: WifiPage,
    help: 'wifi',
  },
  {
    path: '/security',
    group: 'tests',
    i18nKey: 'security',
    icon: Shield,
    iconColorClass: 'text-module-security',
    component: SecurityPage,
    help: 'security',
  },
  {
    path: '/performance',
    group: 'tests',
    i18nKey: 'performance',
    icon: Activity,
    component: PerformancePage,
    help: 'performance',
  },
  {
    path: '/reports',
    group: 'reports',
    i18nKey: 'reports',
    icon: BarChart3,
    iconColorClass: 'text-module-reporting',
    component: ReportsPage,
    help: 'reports',
  },
  {
    path: '/logs',
    group: 'system',
    i18nKey: 'logs',
    icon: ScrollText,
    iconColorClass: 'text-module-reporting',
    component: LogsPage,
    help: 'logs',
  },
  {
    path: '/polling-targets',
    group: 'devices',
    i18nKey: 'pollingTargets',
    icon: ServerCog,
    iconColorClass: 'text-module-security',
    component: DevicesPage,
    help: 'pollingTargets',
  },
  {
    path: '/ipam',
    group: 'networkMonitoring',
    i18nKey: 'ipam',
    icon: Grid3X3,
    iconColorClass: 'text-module-security',
    component: IpamPage,
    help: 'ipam',
  },
  {
    path: '/lifecycle',
    group: 'devices',
    i18nKey: 'lifecycle',
    icon: CalendarClock,
    iconColorClass: 'text-module-security',
    component: LifecyclePage,
    help: 'lifecycle',
  },
  {
    path: '/ip-sla',
    group: 'networkMonitoring',
    i18nKey: 'ipSla',
    icon: Timer,
    iconColorClass: 'text-module-security',
    component: IpSlaPage,
    help: 'ipSla',
  },
  {
    path: '/topology',
    group: 'networkMonitoring',
    i18nKey: 'topology',
    icon: Network,
    iconColorClass: 'text-module-security',
    component: TopologyPage,
    help: 'topology',
  },
  {
    path: '/interfaces',
    group: 'networkMonitoring',
    i18nKey: 'interfaces',
    icon: EthernetPort,
    iconColorClass: 'text-module-security',
    component: InterfacesPage,
    help: 'interfaces',
  },
  {
    path: '/device-configs',
    group: 'devices',
    i18nKey: 'deviceConfigs',
    icon: FileDiff,
    iconColorClass: 'text-module-security',
    component: DeviceConfigsPage,
    help: 'deviceConfigs',
  },
  {
    path: '/windows-inventory',
    group: 'devices',
    i18nKey: 'windowsInventory',
    icon: AppWindow,
    iconColorClass: 'text-module-security',
    component: WindowsInventoryPage,
    help: 'windowsInventory',
  },
  {
    path: '/flows',
    group: 'networkMonitoring',
    i18nKey: 'flows',
    icon: ArrowLeftRight,
    iconColorClass: 'text-module-security',
    component: FlowsPage,
    help: 'flows',
  },
  {
    path: '/alerts',
    group: 'overview',
    i18nKey: 'alerts',
    icon: Bell,
    iconColorClass: 'text-module-security',
    component: AlertsPage,
    help: 'alerts',
  },
];

/**
 * usePages returns the route table with label/title/description/eyebrow
 * resolved against the active locale. A hook rather than a const so
 * react-i18next's languageChanged event re-renders consumers.
 */
export function usePages(): PageConfig[] {
  const { t } = useTranslation('pages');
  return staticPages.map((p) => ({
    path: p.path,
    label: t(`${p.i18nKey}.label`),
    group: p.group,
    // The eyebrow IS the group's label, not a second string a page can get
    // wrong: `network` used to declare one group while the rail filed it
    // under another (#2645). One key, one answer.
    eyebrow: t(`groups.${p.group}`),
    title: t(`${p.i18nKey}.title`),
    description: t(`${p.i18nKey}.description`),
    icon: p.icon,
    iconColorClass: p.iconColorClass,
    component: p.component,
    help: p.help,
  }));
}
