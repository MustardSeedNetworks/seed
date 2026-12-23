/**
 * Sidebar navigation groups for Seed.
 *
 * Groups are labelled by FUNCTION, not by the botanical module metaphor
 * (Sap/Roots/Canopy/Shell/Harvest). This matches where the rest of the
 * product already landed after the strategy reset: code uses meaningful
 * tokens (`module-telemetry/path/wifi/security/reporting`), page copy never
 * used the metaphor, and the marketing site leads with the function and keeps
 * the botanical name only as a parenthetical aside ("Path analysis (Roots)").
 * The sidebar was the lone surface still leading with bare metaphors — and the
 * least self-evident one for a network engineer — so it now leads with the
 * function too (M1, #1452). The botanical names survive as the module accent
 * colour (`module-*` tokens) and in marketing; they are not sidebar headers.
 *
 * Grouping is by user intent (owner-approved layout, 2026-11-30):
 *   - Overview           — the dashboard and the alert feed, first.
 *   - This device        — what Seed's own port sees: link, connectivity, Wi-Fi.
 *   - Tests              — on-demand runs: discover & trace, performance, security.
 *   - Devices            — the SNMP devices Seed polls, their configs and lifecycle.
 *   - Network monitoring — what polling shows across them.
 *   - Results & reports  — reports; one item, so the rail shows no heading.
 *   - System             — logs, last, above the rail footer.
 *
 * Every routable page in pageRegistry must appear here so it is reachable
 * from the sidebar; navGroups.test.ts asserts that parity (guards H3 drift).
 * The sibling projects (niac, stem) ship the same shape via their own
 * navGroups files; mirror this function-first move there as separate PRs.
 *
 * Item labels resolve from the same pages.{i18nKey}.label keys the page
 * registry uses, so the rail and the page header cannot disagree and a
 * translator sees one canonical label per route. Group headings live at
 * pages.groups.* rather than common.sections.*, whose keys name a grouping
 * this file stopped using.
 */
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
  Share2,
  Shield,
  Target,
  Timer,
  Wifi,
} from 'lucide-react';
import { useTranslation } from 'react-i18next';
import type { NavGroupKey } from './pageRegistry';
import type { SidebarNavGroup } from './ui/Sidebar';

/** A rail group whose id is its registry group, so tests can hold the two together. */
export interface SeedNavGroup extends SidebarNavGroup {
  id: NavGroupKey;
}

export function useNavGroups(): SeedNavGroup[] {
  const { t } = useTranslation('pages');
  return [
    {
      id: 'overview',
      label: t('groups.overview'),
      items: [
        {
          path: '/dashboard',
          label: t('dashboard.label'),
          icon: LayoutDashboard,
          accent: 'text-module-telemetry',
        },
        { path: '/alerts', label: t('alerts.label'), icon: Bell },
      ],
    },
    {
      id: 'thisDevice',
      label: t('groups.thisDevice'),
      items: [
        { path: '/link', label: t('link.label'), icon: Network, accent: 'text-module-telemetry' },
        {
          path: '/network',
          label: t('network.label'),
          icon: Server,
          accent: 'text-module-telemetry',
        },
        { path: '/wifi', label: t('wifi.label'), icon: Wifi, accent: 'text-module-wifi' },
      ],
    },
    {
      id: 'tests',
      label: t('groups.tests'),
      items: [
        {
          path: '/autotest',
          label: t('autotest.label'),
          icon: ClipboardCheck,
          accent: 'text-module-telemetry',
        },
        { path: '/path', label: t('path.label'), icon: Route, accent: 'text-module-path' },
        {
          path: '/performance',
          label: t('performance.label'),
          icon: Activity,
          accent: 'text-module-telemetry',
        },
        {
          path: '/security',
          label: t('security.label'),
          icon: Shield,
          accent: 'text-module-security',
        },
      ],
    },
    {
      // NMS pages have no botanical module; they keep the neutral colouring.
      id: 'devices',
      label: t('groups.devices'),
      items: [
        { path: '/polling-targets', label: t('pollingTargets.label'), icon: Target },
        { path: '/device-configs', label: t('deviceConfigs.label'), icon: FileDiff },
        { path: '/windows-inventory', label: t('windowsInventory.label'), icon: AppWindow },
        { path: '/lifecycle', label: t('lifecycle.label'), icon: CalendarClock },
      ],
    },
    {
      id: 'networkMonitoring',
      label: t('groups.networkMonitoring'),
      items: [
        { path: '/topology', label: t('topology.label'), icon: Share2 },
        { path: '/interfaces', label: t('interfaces.label'), icon: EthernetPort },
        { path: '/flows', label: t('flows.label'), icon: ArrowLeftRight },
        { path: '/ip-sla', label: t('ipSla.label'), icon: Timer },
        { path: '/ipam', label: t('ipam.label'), icon: Grid3X3 },
      ],
    },
    {
      id: 'reports',
      label: t('groups.reports'),
      hideHeading: true,
      items: [
        {
          path: '/reports',
          label: t('reports.label'),
          icon: BarChart3,
          accent: 'text-module-reporting',
        },
      ],
    },
    {
      id: 'system',
      label: t('groups.system'),
      items: [{ path: '/logs', label: t('logs.label'), icon: ScrollText }],
    },
  ];
}
